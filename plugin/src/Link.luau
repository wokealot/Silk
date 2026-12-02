local HttpService = game:GetService("HttpService")

export type Status = { Connected: boolean, Ready: boolean, Reason: string?, User: string?, Version: string? }
export type Progress = { Pairs: { { OldId: number, NewId: number } }, Total: number, Handled: number, Failed: number, FailedIds: { number }, State: string, Reason: string?, Done: boolean }
export type CheckItem = { Id: number, Name: string, Status: string }

local Link = {}
Link.__index = Link

export type Link = typeof(setmetatable({} :: {
	Port: number,
	Threads: { thread },
	Stopped: boolean,
}, Link))

local Reasons = {
	[401] = "Silk needs a cookie or API key, check its settings",
	[404] = "Silk is older than the plugin, update Silk",
	[409] = "Silk and the plugin are different versions, update the older one",
	[503] = "Silk is already reuploading",
}

function Link.new(Port : number): Link
	return setmetatable({ Port = Port, Threads = {}, Stopped = false }, Link)
end

function Link.Request(self : Link, Method : string, Path : string, Body : any?): (boolean, number, any)
	local Ok, Response = pcall(HttpService.RequestAsync, HttpService, {
		Url = `http://127.0.0.1:{self.Port}{Path}`,
		Method = Method,
		Headers = { ["Content-Type"] = "application/json" },
		Body = if Body ~= nil then HttpService:JSONEncode(Body) else nil,
	})

	if not Ok then
		return false, 0, nil
	end

	local Decoded = nil
	pcall(function()
		Decoded = HttpService:JSONDecode(Response.Body)
	end)

	return Response.Success, Response.StatusCode, Decoded
end

function Link.Spawn(self : Link, Callback : () -> ())
	table.insert(self.Threads, task.spawn(Callback))
end

function Link.Watch(self : Link, OnStatus : (Status) -> ())
	self:Spawn(function()
		while not self.Stopped do
			local Ok, _, Data = self:Request("GET", "/status")
			if Ok and Data then
				OnStatus({
					Connected = true,
					Ready = Data.ready,
					Reason = if Data.reason ~= "" then Data.reason else nil,
					User = Data.user and Data.user.name,
					Version = Data.version,
				})
			else
				OnStatus({ Connected = false, Ready = false })
			end

			task.wait(1)
		end
	end)
end

function Link.Start(self : Link, Body : { [string]: any }): (boolean, string)
	local Ok, Code, Data = self:Request("POST", "/runs", Body)
	if Ok and Data and Data.id then
		return true, Data.id
	end

	if Code == 0 then
		return false, "Silk isn't running, open Silk.exe first"
	end

	return false, (Data and Data.reason) or Reasons[Code] or `Silk answered with {Code}`
end

function Link.Check(self : Link, Body : { [string]: any }): (boolean, any)
	local Ok, Code, Data = self:Request("POST", "/check", Body)
	if Ok and Data and Data.items then
		local Items: { CheckItem } = {}
		for _, Item in Data.items do
			table.insert(Items, { Id = Item.id, Name = Item.name, Status = Item.status })
		end
		return true, Items
	end

	if Code == 0 then
		return false, "Silk isn't running, open Silk.exe first"
	end

	return false, (Data and Data.reason) or Reasons[Code] or `Silk answered with {Code}`
end

function Link.Follow(self : Link, RunId : string, OnProgress : (Progress) -> ())
	self:Spawn(function()
		local Cursor = 0

		while not self.Stopped do
			local Ok, _, Data = self:Request("GET", `/runs/{RunId}/results?after={Cursor}`)
			if Ok and Data then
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
