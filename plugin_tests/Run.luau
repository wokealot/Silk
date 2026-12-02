local function Mod(Name, Source)
	local M = Instance.new("ModuleScript")
	M.Name = Name
	M.Source = Source
	return require(M)
end
local Scanner = Mod("Scanner", [==[local MeshClasses = { "MeshPart", "SpecialMesh", "FileMesh", "CharacterMesh" }

local Classes = {
	Animation = { "Animation" },
	Sound = { "Sound" },
	Mesh = MeshClasses,
}

export type AssetType = "Animation" | "Sound" | "Mesh"
export type Sources = { Scripts: boolean, Strings: boolean, Numbers: boolean }
export type Found = { [number]: { Instance } }
export type Stats = { Ids: number, Instances: number, Scripts: number }

local function IsAssetId(Text : string): boolean
	return #Text >= 7 and #Text <= 15
end

local function BestId(Text : string): number?
	local Best = nil

	for Match in string.gmatch(Text, "%d+") do
		if IsAssetId(Match) and (Best == nil or #Match > #Best) then
			Best = Match
		end
	end

	return Best and tonumber(Best)
end

local function AllIds(Text : string): { number }
	local Ids = {}
	local Seen = {}

	for Match in string.gmatch(Text, "%d+") do
		if IsAssetId(Match) and not Seen[Match] then
			Seen[Match] = true
			table.insert(Ids, tonumber(Match) :: number)
		end
	end

	return Ids
end

local function ReadUri(Item : Instance): string?
	if Item:IsA("Animation") then
		return Item.AnimationContent.Uri or Item.AnimationId
	elseif Item:IsA("Sound") then
		return Item.AudioContent.Uri or Item.SoundId
	elseif Item:IsA("MeshPart") then
		return Item.MeshId
	elseif Item:IsA("FileMesh") then
		return Item.MeshContent.Uri or Item.MeshId
	end

	return nil
end

local function IdsOf(Item : Instance, Wanted : { [string]: boolean }, Sources : Sources): ({ number }, boolean)
	if Wanted[Item.ClassName] then
		if Item:IsA("CharacterMesh") then
			local Id = Item.MeshId
			return if IsAssetId(string.format("%d", Id)) then { Id } else {}, false
		end

		local Uri = ReadUri(Item)
		local Id = Uri and BestId(Uri)
		return if Id then { Id } else {}, false
	end

	if Sources.Scripts and Item:IsA("LuaSourceContainer") then
		local Ok, Source = pcall(function()
			return (Item :: Script).Source
		end)
		return if Ok then AllIds(Source) else {}, true
	end

	if Sources.Strings and Item:IsA("StringValue") then
		return AllIds(Item.Value), false
	end

	if Sources.Numbers and (Item:IsA("NumberValue") or Item:IsA("IntValue")) then
		local Value = (Item :: NumberValue).Value
		if Value % 1 == 0 and Value > 0 and IsAssetId(string.format("%d", Value)) then
			return { Value }, false
		end
	end

	return {}, false
end

local function Add(Found : Found, Id : number, Item : Instance)
	local List = Found[Id]
	if not List then
		Found[Id] = { Item }
		return
	end

	if not table.find(List, Item) then
		table.insert(List, Item)
	end
end

local function Scan(AssetType : AssetType, Roots : { Instance }, Sources : Sources): (Found, Stats)
	local Wanted = {}
	for _, ClassName in Classes[AssetType] do
		Wanted[ClassName] = true
	end

	local Found: Found = {}
	local Stats: Stats = { Ids = 0, Instances = 0, Scripts = 0 }
	local Visited = 0

	local function Visit(Item : Instance)
		local Ids, IsScript = IdsOf(Item, Wanted, Sources)
		for _, Id in Ids do
			Add(Found, Id, Item)
		end

		if #Ids > 0 then
			Stats.Instances += 1
			Stats.Scripts += if IsScript then 1 else 0
		end

		Visited += 1
		if Visited % 4000 == 0 then
			task.wait()
		end
	end

	for _, Root in Roots do
		if Root ~= game then
			Visit(Root)
		end

		for _, Item in Root:GetDescendants() do
			Visit(Item)
		end
	end

	for _ in Found do
		Stats.Ids += 1
	end

	return Found, Stats
end

return table.freeze({
	Scan = Scan,
	BestId = BestId,
	AllIds = AllIds,
})
]==])
local Swapper = Mod("Swapper", [==[local AssetService = game:GetService("AssetService")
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
]==])
local Root = Instance.new("Folder")
local Anim = Instance.new("Animation", Root)
Anim.AnimationId = "rbxassetid://101143422169079"
local Str = Instance.new("StringValue", Root)
Str.Value = "salt101143422169079pepper"
local Num = Instance.new("NumberValue", Root)
Num.Value = 101143422169079
local Scr = Instance.new("ModuleScript", Root)
Scr.Source = "local A = 12345678 local B = 123456789 local C = 654321 return A"
local Snd = Instance.new("Sound", Root)
Snd.SoundId = "rbxassetid://9120386436"
local Fails = {}
local function Check(Cond, Msg) if not Cond then table.insert(Fails, Msg) end end
local Found, Stats = Scanner.Scan("Animation", {Root}, { Scripts = true, Strings = true, Numbers = true })
Check(Found[101143422169079] and #Found[101143422169079] == 3, "anim id found in anim/string/number " .. tostring(Found[101143422169079] and #Found[101143422169079]))
Check(Found[12345678] ~= nil and Found[123456789] ~= nil, "script ids")
Check(Found[654321] == nil, "6 digit ignored")
Check(Found[9120386436] == nil, "sound not in animation scan")
Check(Stats.Scripts == 1, "stats scripts " .. Stats.Scripts)
local SFound = Scanner.Scan("Sound", {Root}, { Scripts = false, Strings = false, Numbers = false })
Check(SFound[9120386436] ~= nil, "sound scan")
local Changed, Problems = Swapper.Swap(Found, { { OldId = 101143422169079, NewId = 139000000000001 }, { OldId = 12345678, NewId = 87654321 } })
Check(string.find(Anim.AnimationId, "139000000000001") ~= nil, "anim swapped " .. Anim.AnimationId)
Check(Str.Value == "salt139000000000001pepper", "string swapped " .. Str.Value)
Check(Num.Value == 139000000000001, "number swapped")
Check(string.find(Scr.Source, "local A = 87654321 local B = 123456789", 1, true) ~= nil, "script swap " .. Scr.Source .. " " .. table.concat(Problems, ";"))
Root:Destroy()
if #Fails == 0 then return "Silk tests passed (" .. Changed .. " changed)" end
return "FAIL: " .. table.concat(Fails, " | ") .. " problems: " .. table.concat(Problems, ";")
