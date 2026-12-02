local Box = Instance.new("Folder")
local function Mod(Name, Source)
	local M = Instance.new("ModuleScript")
	M.Name = Name
	M.Source = Source
	M.Parent = Box
	return M
end
local PropertiesModule = Mod("Properties", [==[local Sky = { "SkyboxBk", "SkyboxDn", "SkyboxFt", "SkyboxLf", "SkyboxRt", "SkyboxUp", "SunTextureId", "MoonTextureId" }

return table.freeze({
	Animation = {
		Animation = { "AnimationId" },
	},
	Sound = {
		Sound = { "AudioContent", "SoundId" },
	},
	Mesh = {
		MeshPart = { "MeshContent", "MeshId" },
		SpecialMesh = { "MeshContent", "MeshId" },
		FileMesh = { "MeshContent", "MeshId" },
		CharacterMesh = { "MeshId" },
	},
	Image = {
		Decal = { "ColorMapContent", "TextureContent", "Texture" },
		Texture = { "ColorMapContent", "TextureContent", "Texture" },
		ImageLabel = { "ImageContent", "Image" },
		ImageButton = { "ImageContent", "Image" },
		ParticleEmitter = { "TextureContent", "Texture" },
		Beam = { "TextureContent", "Texture" },
		Trail = { "TextureContent", "Texture" },
		MeshPart = { "TextureContent", "TextureID" },
		SpecialMesh = { "TextureContent", "TextureId" },
		FileMesh = { "TextureContent", "TextureId" },
		Sky = Sky,
	},
})
]==])
local ScannerModule = Mod("Scanner", [==[local Properties = require(script.Parent.Properties)

export type AssetType = "Animation" | "Sound" | "Mesh" | "Image"
export type Sources = { Scripts: boolean, Strings: boolean, Numbers: boolean }
export type Found = { [number]: { Instance } }
export type Stats = { Ids: number, Instances: number, Scripts: number }

local function IsAssetId(Text : string): boolean
	return #Text >= 7 and #Text <= 15 and string.sub(Text, 1, 1) ~= "0"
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

local function NumberId(Value : number): number?
	if Value % 1 ~= 0 or Value <= 0 or not IsAssetId(string.format("%d", Value)) then
		return nil
	end

	return Value
end

local function PropertyIds(Item : Instance, Names : { string }): { number }
	local Ids = {}

	for _, Name in Names do
		local Ok, Value = pcall(function()
			return (Item :: any)[Name]
		end)
		local Text = if not Ok then nil elseif typeof(Value) == "Content" then Value.Uri elseif typeof(Value) == "string" then Value else nil
		local Id = if Ok and typeof(Value) == "number" then NumberId(Value) elseif Text then BestId(Text) else nil
		if Id and not table.find(Ids, Id) then
			table.insert(Ids, Id)
		end
	end

	return Ids
end

local function IdsOf(Item : Instance, Wanted : { [string]: { string } }, Sources : Sources, Classes : { [string]: boolean }?): ({ number }, boolean)
	local Names = Wanted[Item.ClassName]
	if Names and Classes and not Classes[Item.ClassName] then
		return {}, false
	end

	if Names then
		return PropertyIds(Item, Names), false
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
		local Id = NumberId((Item :: NumberValue).Value)
		return if Id then { Id } else {}, false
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

local function Scan(AssetType : AssetType, Roots : { Instance }, Sources : Sources, Classes : { [string]: boolean }?): (Found, Stats)
	local Wanted = Properties[AssetType]
	local Found: Found = {}
	local Stats: Stats = { Ids = 0, Instances = 0, Scripts = 0 }
	local Budget = os.clock()

	local function Visit(Item : Instance)
		local Ids, IsScript = IdsOf(Item, Wanted, Sources, Classes)
		for _, Id in Ids do
			Add(Found, Id, Item)
		end

		if #Ids > 0 then
			Stats.Instances += 1
			Stats.Scripts += if IsScript then 1 else 0
		end

		if os.clock() - Budget > 0.004 then
			task.wait()
			Budget = os.clock()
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

local function ScanAll(Roots : { Instance }, Sources : Sources, Classes : { [string]: boolean }?): { [string]: Stats }
	local Shared: { [number]: boolean } = {}
	local Typed: { [string]: { [number]: boolean } } = {}
	local Totals: { [string]: Stats } = {}
	local Budget = os.clock()

	for AssetType in Properties do
		Typed[AssetType] = {}
		Totals[AssetType] = { Ids = 0, Instances = 0, Scripts = 0 }
	end

	local function Visit(Item : Instance)
		for AssetType, Wanted in Properties do
			local Names = Wanted[Item.ClassName]
			if Names and not (AssetType == "Image" and Classes and not Classes[Item.ClassName]) then
				local Ids = PropertyIds(Item, Names)
				for _, Id in Ids do
					Typed[AssetType][Id] = true
				end
				Totals[AssetType].Instances += if #Ids > 0 then 1 else 0
			end
		end

		local Ids, IsScript = IdsOf(Item, {}, Sources)
		for _, Id in Ids do
			Shared[Id] = true
		end
		if #Ids > 0 then
			for _, Total in Totals do
				Total.Instances += 1
				Total.Scripts += if IsScript then 1 else 0
			end
		end

		if os.clock() - Budget > 0.004 then
			task.wait()
			Budget = os.clock()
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

	for AssetType, Ids in Typed do
		for Id in Shared do
			Ids[Id] = true
		end
		for _ in Ids do
			Totals[AssetType].Ids += 1
		end
	end

	return Totals
end

return table.freeze({
	Scan = Scan,
	ScanAll = ScanAll,
	BestId = BestId,
	AllIds = AllIds,
})
]==])
local SwapperModule = Mod("Swapper", [==[local AssetService = game:GetService("AssetService")
local ChangeHistoryService = game:GetService("ChangeHistoryService")
local ScriptEditorService = game:GetService("ScriptEditorService")

local Properties = require(script.Parent.Properties)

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
				pcall(SwapProperty, Item, Name, OldId, NewId)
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
	ScriptEditorService:UpdateSourceAsync(Item, function(Source : string)
		for _, Pair in Pairs do
			Source = ReplaceToken(Source, Pair.OldId, Pair.NewId)
		end
		return Source
	end)
end

local function Swap(Found : { [number]: { Instance } }, AssetType : string, Pairs : { Pair }): (number, { string })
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
				SwapInstance(Item, AssetType, Pair.OldId, Pair.NewId)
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
local Scanner = require(ScannerModule)
local Swapper = require(SwapperModule)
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
local Zeros = Instance.new("StringValue", Root)
Zeros.Value = "color 0000000 and 0000001"
local ZFound = Scanner.Scan("Animation", {Zeros}, { Scripts = false, Strings = true, Numbers = false })
Check(next(ZFound) == nil, "runs of zeros are not ids")
Check(Found[9120386436] == nil, "sound not in animation scan")
Check(Stats.Scripts == 1, "stats scripts " .. Stats.Scripts)
local SFound = Scanner.Scan("Sound", {Root}, { Scripts = false, Strings = false, Numbers = false })
Check(SFound[9120386436] ~= nil, "sound scan")
local Changed, Problems = Swapper.Swap(Found, "Animation", { { OldId = 101143422169079, NewId = 139000000000001 }, { OldId = 12345678, NewId = 87654321 } })
Check(string.find(Anim.AnimationId, "139000000000001") ~= nil, "anim swapped " .. Anim.AnimationId)
Check(Str.Value == "salt139000000000001pepper", "string swapped " .. Str.Value)
Check(Num.Value == 139000000000001, "number swapped")
Check(string.find(Scr.Source, "local A = 87654321 local B = 123456789", 1, true) ~= nil, "script swap " .. Scr.Source .. " " .. table.concat(Problems, ";"))
local Dec = Instance.new("Decal", Root)
Dec.Texture = "rbxassetid://111222333444"
local Lbl = Instance.new("ImageLabel", Root)
Lbl.Image = "rbxassetid://111222333444"
local IFound = Scanner.Scan("Image", {Root}, { Scripts = false, Strings = false, Numbers = false })
Check(IFound[111222333444] and #IFound[111222333444] == 2, "image scan")
Check(IFound[101143422169079] == nil, "anim not in image scan")
local Emitter = Instance.new("ParticleEmitter", Root)
Emitter.Texture = "rbxassetid://555666777888"
local UIOnly = Scanner.Scan("Image", {Root}, { Scripts = false, Strings = false, Numbers = false }, { ImageLabel = true, ImageButton = true })
Check(UIOnly[111222333444] and #UIOnly[111222333444] == 1 and UIOnly[111222333444][1] == Lbl, "ui filter keeps only the image label")
Check(UIOnly[555666777888] == nil, "ui filter skips particle textures")
local All = Scanner.Scan("Image", {Root}, { Scripts = false, Strings = false, Numbers = false })
Check(All[555666777888] ~= nil, "no filter finds particle textures")
local IChanged = Swapper.Swap(IFound, "Image", { { OldId = 111222333444, NewId = 999888777666 } })
Check(string.find(Dec.Texture, "999888777666") ~= nil and string.find(Lbl.Image, "999888777666") ~= nil, "image swapped " .. Dec.Texture .. " " .. Lbl.Image)
Changed += IChanged
Root:Destroy()
Box:Destroy()
if #Fails == 0 then return "Silk tests passed (" .. Changed .. " changed)" end
return "FAIL: " .. table.concat(Fails, " | ") .. " problems: " .. table.concat(Problems, ";")
