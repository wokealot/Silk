local HttpService = game:GetService("HttpService")

export type Status = { Connected: boolean, Ready: boolean, Reason: string?, Problem: string?, Label: string?, User: string?, Version: string?, Accent: string? }
export type Progress = { Pairs: { { OldId: number, NewId: number } }, Total: number, Handled: number, Failed: number, FailedIds: { number }, Reasons: { [string]: number }, State: string, Reason: string?, Done: boolean }
export type CheckItem = { Id: number, Name: string, Status: string }
export type Target = { Id: number, Name: string, IsGroup: boolean }
export type PastRun = { Id: string, Kind: string, Ended: string, Count: number }

local Link = {}
Link.__index = Link

export type Link = typeof(setmetatable({} :: {
	Port: number,
	Host: string,
	Threads: { thread },
	Stopped: boolean,
}, Link))

local Hosts = { "localhost", "127.0.0.1" }

local Reasons = {
	[401] = "Silk needs a cookie or API key, check its settings",
	[404] = "Silk and the plugin are different versions. Update Silk, then restart Studio",
	[409] = "Silk and the plugin are different versions, update the older one",
	[503] = "Silk is already reuploading",
}

function Link.new(Port : number): Link
	return setmetatable({ Port = Port, Host = Hosts[1], Threads = {}, Stopped = false }, Link)
end

local function Disabled(Err : string?): boolean
	return Err ~= nil and string.find(Err, "not enabled", 1, true) ~= nil
end

local function Unreachable(Err : string?): boolean
	if not Err then
		return true
	end

	local Lowered = string.lower(Err)
	return string.find(Lowered, "connectfail", 1, true) ~= nil or string.find(Lowered, "timedout", 1, true) ~= nil or string.find(Lowered, "timed out", 1, true) ~= nil
end

local function Send(Host : string, Port : number, Method : string, Path : string, Encoded : string?): (boolean, any)
	return pcall(HttpService.RequestAsync, HttpService, {
		Url = `http://{Host}:{Port}{Path}`,
		Method = Method,
		Headers = { ["Content-Type"] = "application/json" },
		Body = Encoded,
	})
end

function Link.Request(self : Link, Method : string, Path : string, Body : any?): (boolean, number, any, string?)
	local Encoded = if Body ~= nil then HttpService:JSONEncode(Body) else nil
	local Ok, Response = Send(self.Host, self.Port, Method, Path, Encoded)

	if not Ok and not Disabled(tostring(Response)) then
		for _, Host in Hosts do
			if Host == self.Host then
				continue
			end

			local Again, Other = Send(Host, self.Port, Method, Path, Encoded)
			if Again then
				self.Host = Host
				Ok, Response = Again, Other
				break
			end
		end
	end

	if not Ok then
		return false, 0, nil, tostring(Response)
	end

	local Decoded = nil
	pcall(function()
		Decoded = HttpService:JSONDecode(Response.Body)
	end)

	return Response.Success, Response.StatusCode, Decoded, nil
end

local function Explain(Code : number, Data : any, Err : string?): string
	if Disabled(Err) then
		return "HTTP requests are off for this place. Turn on Allow HTTP Requests in Game Settings > Security"
	end

	if Code == 0 then
		return if Unreachable(Err) then "Silk isn't running, open Silk.exe first" else `Studio blocked the request to Silk: {Err}`
	end

	if Data and Data.reason and Data.reason ~= "" then
		return Data.reason
	end

	return Reasons[Code] or `Silk answered with {Code}`
end

local function Report(Method : string, Path : string, Code : number, Data : any, Err : string?): string
	local Why = Explain(Code, Data, Err)
	local Detail = if Err then ` ({Err})` elseif Code ~= 0 then ` (HTTP {Code})` else ""
	warn(`[Silk] {Method} {string.match(Path, "^[^?]+")} failed: {Why}{Detail}`)
	return Why
end

function Link.Spawn(self : Link, Callback : () -> ())
	table.insert(self.Threads, task.spawn(Callback))
end

function Link.Watch(self : Link, OnStatus : (Status) -> ())
	self:Spawn(function()
		local Warned: string? = nil

		while not self.Stopped do
			local Ok, Code, Data, Err = self:Request("GET", "/status")
			if Ok and Data then
				Warned = nil
				OnStatus({
					Connected = true,
					Ready = Data.ready,
					Reason = if Data.reason ~= "" then Data.reason else nil,
					User = Data.user and Data.user.name,
					Version = Data.version,
					Accent = Data.accent,
				})
			else
				local Problem = Explain(Code, Data, Err)
				local Down = Code == 0 and Unreachable(Err)
				local Label = if Disabled(Err) then "Turn on HTTP requests" elseif Down then "Silk isn't running" elseif Code == 0 then "Studio blocked Silk" else "Silk isn't answering"
				if not Down and Warned ~= Problem then
					Warned = Problem
					local Detail = if Code ~= 0 then ` (HTTP {Code})` else ""
					warn(`[Silk] Can't reach Silk: {Problem}{Detail}`)
				end

				OnStatus({ Connected = false, Ready = false, Problem = Problem, Label = Label })
			end

			task.wait(1)
		end
	end)
end

function Link.Start(self : Link, Body : { [string]: any }): (boolean, string)
	local Ok, Code, Data, Err = self:Request("POST", "/runs", Body)
	if Ok and Data and Data.id then
		return true, Data.id
	end

	return false, Report("POST", "/runs", Code, Data, Err)
end

function Link.Check(self : Link, Body : { [string]: any }, OnProgress : ((number, number) -> boolean)?): (boolean, any, number?)
	local Ids = Body.ids
	local Items: { CheckItem } = {}
	local QuotaLeft = nil

	for Start = 1, #Ids, 50 do
		local Part = table.clone(Body)
		Part.ids = table.move(Ids, Start, math.min(Start + 49, #Ids), 1, {})

		local Ok, Code, Data, Err = self:Request("POST", "/check", Part)
		if not Ok or not Data or not Data.items then
			return false, Report("POST", "/check", Code, Data, Err), nil
		end

		for _, Item in Data.items do
			table.insert(Items, { Id = Item.id, Name = Item.name, Status = Item.status })
		end
		QuotaLeft = Data.quotaLeft

		if OnProgress and not OnProgress(#Items, #Ids) then
			return false, "Cancelled.", nil
		end
	end

	return true, Items, QuotaLeft
end

function Link.Known(self : Link, Ids : { number }): { [number]: string }
	local Kinds = {}

	for Start = 1, #Ids, 1000 do
		local Ok, _, Data = self:Request("POST", "/known", { ids = table.move(Ids, Start, math.min(Start + 999, #Ids), 1, {}) })
		if not Ok or not Data or not Data.kinds then
			break
		end

		for Id, Kind in Data.kinds do
			Kinds[tonumber(Id) :: number] = Kind
		end
	end

	return Kinds
end

function Link.Targets(self : Link): (boolean, any)
	local Ok, Code, Data, Err = self:Request("GET", "/targets")
	if not Ok or not Data or not Data.user then
		return false, Report("GET", "/targets", Code, Data, Err)
	end

	local Targets: { Target } = { { Id = Data.user.id, Name = Data.user.name, IsGroup = false } }
	for _, Group in Data.groups or {} do
		table.insert(Targets, { Id = Group.id, Name = Group.name, IsGroup = true })
	end
	return true, Targets
end

function Link.History(self : Link, PlaceId : number): (boolean, any)
	local Path = `/history?placeId={PlaceId}`
	local Ok, Code, Data, Err = self:Request("GET", Path)
	if not Ok or not Data or not Data.runs then
		return false, Report("GET", Path, Code, Data, Err)
	end

	local Runs: { PastRun } = {}
	for _, Run in Data.runs do
		table.insert(Runs, { Id = Run.id, Kind = Run.assetType, Ended = Run.ended, Count = Run.count })
	end
	return true, Runs
end

function Link.Pairs(self : Link, RunId : string): (boolean, any)
	local Path = `/history/{RunId}`
	local Ok, Code, Data, Err = self:Request("GET", Path)
	if not Ok or not Data or not Data.pairs then
		return false, Report("GET", Path, Code, Data, Err)
	end

	local Reversed = {}
	for _, Pair in Data.pairs do
		table.insert(Reversed, { OldId = Pair.newId, NewId = Pair.oldId })
	end
	return true, Reversed
end

function Link.Cancel(self : Link, RunId : string)
	self:Request("POST", `/runs/{RunId}/cancel`)
end

function Link.Follow(self : Link, RunId : string, OnProgress : (Progress) -> ())
	self:Spawn(function()
		local Cursor = 0
		local Misses = 0

		while not self.Stopped do
			local Path = `/runs/{RunId}/results?after={Cursor}`
			local Ok, Code, Data, Err = self:Request("GET", Path)
			if not Ok then
				Misses += 1
				if Misses == 5 then
					OnProgress({ Pairs = {}, Total = 0, Handled = 0, Failed = 0, FailedIds = {}, Reasons = {}, State = if Code == 404 then "Lost" else "Paused", Reason = Report("GET", Path, Code, Data, Err), Done = Code == 404 })
					if Code == 404 then
						return
					end
				end
			end

			if Ok and Data then
				Misses = 0
				local Pairs = {}
				for _, Pair in Data.pairs do
					table.insert(Pairs, { OldId = Pair.oldId, NewId = Pair.newId })
				end

				Cursor = Data.next
				OnProgress({
					Pairs = Pairs,
					Total = Data.total,
					Handled = Data.handled,
					Failed = Data.failed,
					FailedIds = Data.failedIds or {},
					Reasons = Data.reasons or {},
					State = Data.state,
					Reason = if Data.reason ~= "" then Data.reason else nil,
					Done = Data.done,
				})

				if Data.done then
					return
				end
			end

			task.wait(1)
		end
	end)
end

function Link.Destroy(self : Link)
	self.Stopped = true
	for _, Thread in self.Threads do
		if coroutine.status(Thread) == "suspended" then
			task.cancel(Thread)
		end
	end
	table.clear(self.Threads)
end

return Link
