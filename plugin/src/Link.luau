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
	Online: boolean,
	SeenAt: number,
}, Link))

local Cancelled = "Cancelled."
local SlowAfter = 8
local BatchSize = 50
local BatchesAtOnce = 4

local Hosts = { "localhost", "127.0.0.1" }

local Reasons = {
	[401] = "Silk needs a cookie or API key, check its settings",
	[404] = "Silk and the plugin are different versions. Update Silk, then restart Studio",
	[409] = "Silk and the plugin are different versions, update the older one",
	[503] = "Silk is already reuploading",
}

function Link.new(Port : number): Link
	return setmetatable({ Port = Port, Host = Hosts[1], Threads = {}, Stopped = false, Online = false, SeenAt = 0 }, Link)
end

local function Disabled(Err : string?): boolean
	return Err ~= nil and string.find(Err, "not enabled", 1, true) ~= nil
end

local function Unreachable(Err : string?): boolean
	if not Err then
		return true
	end

	return string.find(string.lower(Err), "connectfail", 1, true) ~= nil
end

local function TimedOut(Err : string?): boolean
	if not Err then
		return false
	end

	local Lowered = string.lower(Err)
	return string.find(Lowered, "timedout", 1, true) ~= nil or string.find(Lowered, "timed out", 1, true) ~= nil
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

	local Failure = tostring(Response)
	if not Ok and not Disabled(Failure) and not Unreachable(Failure) and not TimedOut(Failure) then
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

	self.SeenAt = os.clock()
	local Decoded = nil
	pcall(function()
		Decoded = HttpService:JSONDecode(Response.Body)
	end)

	return Response.Success, Response.StatusCode, Decoded, nil
end

function Link.Await(self : Link, Method : string, Path : string, Body : any?, Halted : () -> boolean): (boolean, number, any, string?)
	local Done = false
	local Ok, Code, Data, Err = false, 0, nil, nil
	self:Spawn(function()
		Ok, Code, Data, Err = self:Request(Method, Path, Body)
		Done = true
	end)

	while not Done do
		if Halted() then
			return false, 0, nil, Cancelled
		end
		task.wait(0.05)
	end
	return Ok, Code, Data, Err
end

local function Explain(Code : number, Data : any, Err : string?): string
	if Disabled(Err) then
		return "HTTP requests are off for this place. Turn on Allow HTTP Requests in Game Settings > Security"
	end

	if Code == 0 and TimedOut(Err) then
		return "Silk took too long to answer. Try again in a moment"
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
	for Index = #self.Threads, 1, -1 do
		if coroutine.status(self.Threads[Index]) == "dead" then
			table.remove(self.Threads, Index)
		end
	end
	table.insert(self.Threads, task.spawn(Callback))
end

function Link.Watch(self : Link, Active : () -> boolean, OnStatus : (Status) -> ())
	local Asked: number? = nil
	local Open = false
	local OpenedAt = 0
	local Clogged = false

	local function Report(Current : Status)
		self.Online = Current.Connected
		local Ok, Err = pcall(OnStatus, Current)
		if not Ok then
			warn(`[Silk] Couldn't update the panel: {Err}`)
		end
	end

	self:Spawn(function()
		while not self.Stopped do
			if Active() ~= Open then
				Report({ Connected = false, Ready = false, Label = "Connecting" })
				OpenedAt = os.clock()
				Open = not Open
			end

			local Now = os.clock()
			local Limit = if self.Online then 40 else SlowAfter
			if Open and Asked and Now - math.max(Asked, OpenedAt) > Limit and Now - self.SeenAt > Limit then
				Report({
					Connected = false,
					Ready = false,
					Label = "Studio is backed up",
					Problem = "Studio's local requests are backed up, so Silk can't connect yet. Another plugin is probably calling an app that isn't open. Turn that plugin off, then restart Studio",
				})
				if not Clogged then
					Clogged = true
					warn("[Silk] Studio is taking a long time to send local requests. Another plugin is probably calling a localhost app that isn't open, and Silk has to wait behind it. Turn that plugin off (or open its app), then restart Studio.")
				end
			end
			task.wait(0.2)
		end
	end)

	self:Spawn(function()
		local Warned: string? = nil

		while not self.Stopped do
			if not Open then
				task.wait(0.1)
				continue
			end

			Asked = os.clock()
			local Ok, Code, Data, Err = self:Request("GET", "/status")
			local Took = os.clock() - (Asked :: number)
			Asked = nil
			if not Open or not Active() then
				task.wait(0.1)
				continue
			end

			if Ok and Data then
				Warned = nil
				Report({
					Connected = true,
					Ready = Data.ready,
					Reason = if Data.reason ~= "" then Data.reason else nil,
					User = Data.user and Data.user.name,
					Version = Data.version,
					Accent = Data.accent,
				})
			else
				local Problem = Explain(Code, Data, Err)
				local Down = Code == 0 and (Unreachable(Err) or TimedOut(Err))
				local Label = if Disabled(Err) then "Turn on HTTP requests" elseif Code == 0 and TimedOut(Err) then "Silk isn't answering" elseif Down then "Silk isn't running" elseif Code == 0 then "Studio blocked Silk" else "Silk isn't answering"
				if not Down and Warned ~= Problem then
					Warned = Problem
					local Detail = if Code ~= 0 then ` (HTTP {Code})` else ""
					warn(`[Silk] Can't reach Silk: {Problem}{Detail}`)
				end

				if Took < SlowAfter or self.Online then
					Report({ Connected = false, Ready = false, Problem = Problem, Label = Label })
				end
			end

			task.wait(if Ok then 1 else 2)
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

function Link.Check(self : Link, Body : { [string]: any }, OnProgress : (number, number) -> (), Halted : () -> boolean): (boolean, any, number?)
	local Ids = Body.ids
	local Batches = math.ceil(#Ids / BatchSize)
	local Workers = math.min(Batches, BatchesAtOnce)
	local CheckId = HttpService:GenerateGUID(false)
	local Results: { { any } } = {}
	local QuotaLeft: number? = nil
	local Failure: string? = nil
	local Next = 1
	local Checked = 0
	local Finished = 0

	local function Over(): boolean
		return Failure ~= nil or Halted()
	end

	local function RunBatch(Index : number)
		local First = (Index - 1) * BatchSize + 1
		local Part = table.clone(Body)
		Part.checkId = CheckId
		Part.ids = table.move(Ids, First, math.min(First + BatchSize - 1, #Ids), 1, {})

		local Ok, Code, Data, Err = false, 0, nil, nil
		for _ = 1, 3 do
			Ok, Code, Data, Err = self:Await("POST", "/check", Part, Over)
			if Code ~= 504 or Over() then
				break
			end
		end

		if Over() then
			return
		end

		if not Ok or not Data or not Data.items then
			Failure = Report("POST", "/check", Code, Data, Err)
			return
		end

		Results[Index] = Data.items
		QuotaLeft = Data.quotaLeft
		Checked += #Part.ids
		OnProgress(Checked, #Ids)
	end

	for _ = 1, Workers do
		self:Spawn(function()
			while Next <= Batches and not Over() do
				local Index = Next
				Next += 1
				local Ok, Err = pcall(RunBatch, Index)
				if not Ok then
					Failure = tostring(Err)
				end
			end
			Finished += 1
		end)
	end

	while Finished < Workers and not Over() do
		task.wait(0.05)
	end

	if Over() then
		self:Spawn(function()
			self:Request("POST", "/check/cancel", { checkId = CheckId })
		end)
		return false, if Halted() then Cancelled else Failure, nil
	end

	local Items: { CheckItem } = {}
	for Index = 1, Batches do
		for _, Item in Results[Index] do
			table.insert(Items, { Id = Item.id, Name = Item.name, Status = Item.status })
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

function Link.Cancel(self : Link, RunId : string): boolean
	for Try = 1, 3 do
		local Ok, Code = self:Request("POST", `/runs/{RunId}/cancel`)
		if Ok or Code == 404 then
			return true
		end
		task.wait(Try)
	end
	return false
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
