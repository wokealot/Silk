local AssetService = game:GetService("AssetService")
local ChangeHistoryService = game:GetService("ChangeHistoryService")
local ScriptEditorService = game:GetService("ScriptEditorService")

export type Pair = { OldId: number, NewId: number }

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

	Part:ApplyMesh(Temp)
	Temp:Destroy()
end

local function SwapInstance(Item : Instance, OldId : number, NewId : number)
	if Item:IsA("Animation") then
		Item.AnimationContent = Content.fromUri(ReplaceToken(Item.AnimationContent.Uri or Item.AnimationId, OldId, NewId))
	elseif Item:IsA("Sound") then
		Item.AudioContent = Content.fromUri(ReplaceToken(Item.AudioContent.Uri or Item.SoundId, OldId, NewId))
	elseif Item:IsA("MeshPart") then
		SwapMeshPart(Item, NewId)
	elseif Item:IsA("CharacterMesh") then
		Item.MeshId = NewId
	elseif Item:IsA("FileMesh") then
		Item.MeshContent = Content.fromUri(ReplaceToken(Item.MeshContent.Uri or Item.MeshId, OldId, NewId))
	elseif Item:IsA("StringValue") then
		Item.Value = ReplaceToken(Item.Value, OldId, NewId)
	elseif Item:IsA("NumberValue") or Item:IsA("IntValue") then
		if (Item :: NumberValue).Value == OldId then
			(Item :: NumberValue).Value = NewId
		end
	end
end

local function SwapScript(Item : LuaSourceContainer, Pairs : { Pair })
	ScriptEditorService:UpdateSourceAsync(Item, function(Source : string)
		for _, Pair in Pairs do
			Source = ReplaceToken(Source, Pair.OldId, Pair.NewId)
		end
		return Source
	end)
end

local function Swap(Found : { [number]: { Instance } }, Pairs : { Pair }): (number, { string })
	local Scripts: { [LuaSourceContainer]: { Pair } } = {}
	local Problems = {}
	local Changed = 0
	local Recording = ChangeHistoryService:TryBeginRecording("Silk swap ids")

	local function Try(Callback : () -> (), Item : Instance)
		local Ok, Err = pcall(Callback)
		if Ok then
			Changed += 1
			return
		end

		table.insert(Problems, `{Item:GetFullName()}: {Err}`)
	end

	for _, Pair in Pairs do
		for _, Item in Found[Pair.OldId] or {} do
			if Item:IsA("LuaSourceContainer") then
				Scripts[Item] = Scripts[Item] or {}
				table.insert(Scripts[Item], Pair)
				continue
			end

			Try(function()
				SwapInstance(Item, Pair.OldId, Pair.NewId)
			end, Item)

			if Changed % 50 == 0 then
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

	return Changed, Problems
end

return table.freeze({
	Swap = Swap,
	ReplaceToken = ReplaceToken,
})
