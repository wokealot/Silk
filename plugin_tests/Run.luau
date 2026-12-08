local Box = Instance.new("Folder")
local function Mod(Name, Source)
	local M = Instance.new("ModuleScript")
	M.Name = Name
	M.Source = Source
	M.Parent = Box
	return M
end
local PropertiesModule = Mod("Properties", [==[local Maps = { "ColorMapContent", "ColorMap", "NormalMapContent", "NormalMap", "MetalnessMapContent", "MetalnessMap", "RoughnessMapContent", "RoughnessMap" }
local Sky = { "SkyboxBk", "SkyboxDn", "SkyboxFt", "SkyboxLf", "SkyboxRt", "SkyboxUp", "SunTextureId", "MoonTextureId" }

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
		SurfaceAppearance = Maps,
		MaterialVariant = Maps,
		ScrollingFrame = { "TopImageContent", "TopImage", "MidImageContent", "MidImage", "BottomImageContent", "BottomImage" },
		ImageHandleAdornment = { "Image" },
		Shirt = { "ShirtTemplate" },
		Pants = { "PantsTemplate" },
		ShirtGraphic = { "Graphic" },
		Tool = { "TextureContent", "TextureId" },
		Sky = Sky,
	},
})
]==])
local ScannerModule = Mod("Scanner", [==[local Properties = require(script.Parent.Properties)

export type AssetType = "Animation" | "Sound" | "Mesh" | "Image"
export type Sources = { Scripts: boolean, Strings: boolean, Numbers: boolean }
export type Found = { [number]: { Instance } }
export type Stats = { Ids: number, Instances: number, Scripts: number }
export type Survey = {
	Typed: { [string]: { [number]: boolean } },
	Instances: { [string]: number },
	Loose: { [number]: boolean },
	Groups: { { Ids: { number }, IsScript: boolean } },
}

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

local NotAssets = { "userid", "placeid", "gameid", "universeid", "groupid", "creatorid", "ownerid", "badge", "gamepass", "product" }

local function Skips(Line : string): boolean
	local Lowered = string.lower(Line)
	if string.find(Lowered, "rbxasset", 1, true) or string.find(Lowered, "asset/?id", 1, true) then
		return false
	end

	for _, Word in NotAssets do
		if string.find(Lowered, Word, 1, true) then
			return true
		end
	end

	return false
end

local function ScriptIds(Source : string): { number }
	local Kept = {}

	for Line in string.gmatch(Source, "[^\n]+") do
		if not Skips(Line) then
			table.insert(Kept, Line)
		end
	end

	return AllIds(table.concat(Kept, "\n"))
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
		return if Ok then ScriptIds(Source) else {}, true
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

local function ScanAll(Roots : { Instance }, Sources : Sources, Classes : { [string]: boolean }?): Survey
	local Survey: Survey = { Typed = {}, Instances = {}, Loose = {}, Groups = {} }
	local Budget = os.clock()

	for AssetType in Properties do
		Survey.Typed[AssetType] = {}
		Survey.Instances[AssetType] = 0
	end

	local function Visit(Item : Instance)
		for AssetType, Wanted in Properties do
			local Names = Wanted[Item.ClassName]
			if Names and not (AssetType == "Image" and Classes and not Classes[Item.ClassName]) then
				local Ids = PropertyIds(Item, Names)
				for _, Id in Ids do
					Survey.Typed[AssetType][Id] = true
				end
				Survey.Instances[AssetType] += if #Ids > 0 then 1 else 0
			end
		end

		local Ids, IsScript = IdsOf(Item, {}, Sources)
		for _, Id in Ids do
			Survey.Loose[Id] = true
		end
		if #Ids > 0 then
			table.insert(Survey.Groups, { Ids = Ids, IsScript = IsScript })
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

	return Survey
end

local function Count(Survey : Survey, Kinds : { [number]: string }): { [string]: Stats }
	local Totals: { [string]: Stats } = {}

	for AssetType, Typed in Survey.Typed do
		local Total = { Ids = 0, Instances = Survey.Instances[AssetType], Scripts = 0 }
		local Seen = {}
		for Id in Typed do
			Seen[Id] = true
			Total.Ids += 1
		end

		for _, Group in Survey.Groups do
			local Fits = false
			for _, Id in Group.Ids do
				local Kind = Kinds[Id]
				if Kind ~= nil and Kind ~= AssetType then
					continue
				end

				Fits = true
				if not Seen[Id] then
					Seen[Id] = true
					Total.Ids += 1
				end
			end

			if Fits then
				Total.Instances += 1
				Total.Scripts += if Group.IsScript then 1 else 0
			end
		end

		Totals[AssetType] = Total
	end

	return Totals
end

return table.freeze({
	Scan = Scan,
	ScanAll = ScanAll,
	Count = Count,
	BestId = BestId,
	AllIds = AllIds,
	Skips = Skips,
})
]==])
local SwapperModule = Mod("Swapper", [==[local AssetService = game:GetService("AssetService")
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
	ScriptEditorService:UpdateSourceAsync(Item, function(Source : string)
		return (string.gsub(Source, "[^\n]+", function(Line : string)
			if Scanner.Skips(Line) then
				return Line
			end

			for _, Pair in Pairs do
				Line = ReplaceToken(Line, Pair.OldId, Pair.NewId)
			end
			return Line
		end))
	end)
end

local function Swap(Found : { [number]: { Instance } }, AssetType : string, Pairs : { Pair }): (number, { string }, Instance?)
	local Scripts: { [LuaSourceContainer]: { Pair } } = {}
	local Problems = {}
	local Changed = 0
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

	return Changed, Problems, Halted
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
local CRoot = Instance.new("Folder")
local CAnim = Instance.new("Animation", CRoot)
CAnim.AnimationId = "rbxassetid://700000000001"
local CSnd = Instance.new("Sound", CRoot)
CSnd.SoundId = "rbxassetid://700000000004"
local CScr = Instance.new("ModuleScript", CRoot)
CScr.Source = "local A = 700000000002 local B = 700000000003 return A"
local Survey = Scanner.ScanAll({CRoot}, { Scripts = true, Strings = true, Numbers = false })
local Loose = Scanner.Count(Survey, {})
Check(Loose.Animation.Ids == 3 and Loose.Sound.Ids == 3, "unchecked script ids count for every type " .. Loose.Animation.Ids .. " " .. Loose.Sound.Ids)
local Known = Scanner.Count(Survey, { [700000000002] = "Sound", [700000000003] = "none" })
Check(Known.Animation.Ids == 1 and Known.Animation.Instances == 1 and Known.Animation.Scripts == 0, "animation tile only counts animations " .. Known.Animation.Ids .. " " .. Known.Animation.Instances .. " " .. Known.Animation.Scripts)
Check(Known.Sound.Ids == 2 and Known.Sound.Instances == 2 and Known.Sound.Scripts == 1, "sound tile counts the sound in the script " .. Known.Sound.Ids .. " " .. Known.Sound.Instances .. " " .. Known.Sound.Scripts)
Check(Known.Mesh.Ids == 0 and Known.Mesh.Instances == 0, "mesh tile is empty " .. Known.Mesh.Ids)
CRoot:Destroy()
Root:Destroy()
Box:Destroy()
if #Fails == 0 then return "Silk tests passed (" .. Changed .. " changed)" end
return "FAIL: " .. table.concat(Fails, " | ") .. " problems: " .. table.concat(Problems, ";")
