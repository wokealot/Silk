local Properties = require(script.Parent.Properties)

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
