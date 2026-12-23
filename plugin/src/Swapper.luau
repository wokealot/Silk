local AssetService = game:GetService("AssetService")
local ChangeHistoryService = game:GetService("ChangeHistoryService")
local ScriptEditorService = game:GetService("ScriptEditorService")

local Properties = require(script.Parent.Properties)
local Scanner = require(script.Parent.Scanner)

export type Pair = { OldId: number, NewId: number }

local Unsafe = "the mesh swap changed this part's texture or size"

local function Digits(Id : number): string
	return string.format("%d", Id)
end

local function ReplaceToken(Text : string, OldId : number, NewId : number): string
	return (string.gsub(Text, `%f[%d]{Digits(OldId)}%f[%D]`, Digits(NewId)))
end

local function SwapMeshPart(Part : MeshPart, NewId : number)
	local Temp = AssetService:CreateMeshPartAsync(Content.fromAssetId(NewId), {
		CollisionFidelity = Part.CollisionFidelity,
		RenderFidelity = Part.RenderFidelity,
	})

	local Texture = Part.TextureContent
	local DoubleSided = Part.DoubleSided
	local Size = Part.Size

	Part:ApplyMesh(Temp)
	Temp:Destroy()

	Part.TextureContent = Texture
	Part.DoubleSided = DoubleSided
	Part.Size = Size

	if Part.TextureContent.Uri ~= Texture.Uri or (Part.Size - Size).Magnitude > 0.001 then
		error(Unsafe, 0)
	end
end

local function SwapContent(Item : Instance, Name : string, Value : Content, OldId : number, NewId : number)
	local Uri = Value.Uri
	if not Uri or not string.find(Uri, Digits(OldId), 1, true) then
		return
	end

	if Item:IsA("MeshPart") and Name == "MeshContent" then
		SwapMeshPart(Item, NewId)
		return
	end

	(Item :: any)[Name] = Content.fromUri(ReplaceToken(Uri, OldId, NewId))
end

local function SwapProperty(Item : Instance, Name : string, OldId : number, NewId : number)
	local Ok, Value = pcall(function()
		return (Item :: any)[Name]
	end)
	if not Ok then
		return
	end

	if typeof(Value) == "Content" then
		SwapContent(Item, Name, Value, OldId, NewId)
		return
	end

	if typeof(Value) == "number" then
		if Value == OldId then
			(Item :: any)[Name] = NewId
		end
		return
	end

	if typeof(Value) ~= "string" or not string.find(Value, Digits(OldId), 1, true) then
		return
	end

	if Item:IsA("MeshPart") and Name == "MeshId" then
		SwapMeshPart(Item, NewId)
		return
	end

	(Item :: any)[Name] = ReplaceToken(Value, OldId, NewId)
end

local function SwapInstance(Item : Instance, AssetType : string, OldId : number, NewId : number)
	local Names = Properties[AssetType][Item.ClassName]
	if Names then
		for _, Name in Names do
			if string.sub(Name, -7) == "Content" then
				local Ok, Err = pcall(SwapProperty, Item, Name, OldId, NewId)
				if not Ok and Err == Unsafe then
					error(Err, 0)
				end
				continue
			end

			SwapProperty(Item, Name, OldId, NewId)
		end
		return
	end

	if Item:IsA("StringValue") then
		Item.Value = ReplaceToken(Item.Value, OldId, NewId)
	elseif Item:IsA("NumberValue") or Item:IsA("IntValue") then
		SwapProperty(Item, "Value", OldId, NewId)
	end
end

local function SwapScript(Item : LuaSourceContainer, Pairs : { Pair })
	local NewIds: { [string]: string } = {}
	for _, Pair in Pairs do
		NewIds[Digits(Pair.OldId)] = Digits(Pair.NewId)
	end

	ScriptEditorService:UpdateSourceAsync(Item, function(Source : string)
		return (string.gsub(Source, "[^\n]+", function(Line : string)
			if Scanner.Skips(Line) then
				return Line
			end

			return (string.gsub(Line, "%d+", NewIds))
		end))
	end)
end

local function Swap(Found : { [number]: { Instance } }, AssetType : string, Pairs : { Pair }): (number, { string }, Instance?)
	local Scripts: { [LuaSourceContainer]: { Pair } } = {}
	local Problems = {}
	local Changed = 0
	local Tried = 0
	local Halted: Instance? = nil
	local Recording = ChangeHistoryService:TryBeginRecording("Silk swap ids")

	local function Try(Callback : () -> (), Item : Instance)
		local Ok, Err = pcall(Callback)
		if Ok then
			Changed += 1
			return
		end

		Halted = Halted or if Err == Unsafe then Item else nil
		table.insert(Problems, `{Item:GetFullName()}: {Err}`)
	end

	for _, Pair in Pairs do
		for _, Item in Found[Pair.OldId] or {} do
			if Halted then
				break
			end

			if Item:IsA("LuaSourceContainer") then
				Scripts[Item] = Scripts[Item] or {}
				table.insert(Scripts[Item], Pair)
				continue
			end

			Try(function()
				SwapInstance(Item, AssetType, Pair.OldId, Pair.NewId)
			end, Item)

			Tried += 1
			if Tried % 50 == 0 then
				task.wait()
			end
		end
	end

	for Item, ScriptPairs in Scripts do
		Try(function()
			SwapScript(Item, ScriptPairs)
		end, Item)
	end

	if Recording then
		ChangeHistoryService:FinishRecording(Recording, Enum.FinishRecordingOperation.Commit)
	end

	return Changed, Problems, Halted
end

return table.freeze({
	Swap = Swap,
	ReplaceToken = ReplaceToken,
})
