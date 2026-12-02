local MeshClasses = { "MeshPart", "SpecialMesh", "FileMesh", "CharacterMesh" }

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
