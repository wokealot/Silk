local MarketplaceService = game:GetService("MarketplaceService")
local RunService = game:GetService("RunService")
local Selection = game:GetService("Selection")

local Faye = require(script.Parent.Packages.Faye)
local Link = require(script.Parent.Link)
local Scanner = require(script.Parent.Scanner)
local Swapper = require(script.Parent.Swapper)
local Theme = require(script.Parent.Theme)

local PointingHand = "rbxasset://SystemCursors/PointingHand"

local Glide = Faye.Info(0.35, Enum.EasingStyle.Quint, Enum.EasingDirection.Out)
local Hover = Faye.SpringInfo(0.36, 0.95, 0.5)
local Press = Faye.SpringInfo(0.15, 0.75, 0.4)
local Pop = Faye.SpringInfo(0.5, 1, 0.5)
local Enter = Faye.SpringInfo(0.45, 0.9, 0.5)
local Squish = Faye.SpringInfo(0.45, 1.1, 0.32)
local Fade = Faye.Info(0.25, Enum.EasingStyle.Sine)
local Tint = Faye.Info(0.2, Enum.EasingStyle.Sine)
local Stagger = 0.022
local Lowered = UDim2.fromOffset(0, 24)

local AssetTypes = { "Animation", "Sound", "Mesh", "Image" }
local SourceNames = { "Scripts", "Strings", "Numbers" }
local DefaultSources = { Scripts = true, Strings = true, Numbers = false }

local Tags = {
	upload = "New",
	reuploaded = "Done before",
	yours = "Yours",
}
local Wanted = { upload = true, reuploaded = true }
local Matching = { upload = true, reuploaded = true, yours = true }
local Words = { Animation = "animations", Sound = "sounds", Mesh = "meshes", Image = "images" }
local Titles = { Review = "Review", Targets = "Upload to", Quota = "Not enough sound uploads", Swapped = "Swapped" }
local MaxRows = 300

local ImageKinds = {
	{ Name = "Decals", Classes = { "Decal", "Texture" } },
	{ Name = "UI", Classes = { "ImageLabel", "ImageButton" } },
	{ Name = "Particles", Classes = { "ParticleEmitter", "Beam", "Trail" } },
	{ Name = "Meshes", Classes = { "MeshPart", "SpecialMesh", "FileMesh" } },
	{ Name = "Sky", Classes = { "Sky" } },
}
local DefaultKinds = { Decals = true, UI = true, Particles = true, Meshes = true, Sky = true }

local ServiceNames = { "Workspace", "Lighting", "MaterialService", "ReplicatedFirst", "ReplicatedStorage", "ServerScriptService", "ServerStorage", "StarterGui", "StarterPack", "StarterPlayer", "SoundService", "Teams", "TextChatService" }

local function PlaceRoots(): { Instance }
	local Roots = {}
	for _, Name in ServiceNames do
		local Service = game:FindFirstChildOfClass(Name)
		if Service then
			table.insert(Roots, Service)
		end
	end
	return Roots
end

local function Setting(Plugin : Plugin, Key : string, Default : any): any
	local Value = Plugin:GetSetting(Key)
	if Value == nil then
		return Default
	end

	return Value
end

local function Owner(): (number, boolean)
	if game.CreatorId ~= 0 then
		return game.CreatorId, game.CreatorType == Enum.CreatorType.Group
	end

	local Ok, Info = pcall(MarketplaceService.GetProductInfoAsync, MarketplaceService, game.PlaceId)
	if not Ok then
		return 0, false
	end

	return Info.Creator.CreatorTargetId, Info.Creator.CreatorType == "Group"
end

local function TimeLeft(Samples : { { number } }, Handled : number, Total : number): string?
	local Now = os.clock()
	while #Samples > 1 and Now - Samples[1][1] > 120 do
		table.remove(Samples, 1)
	end
	table.insert(Samples, { Now, Handled })

	local First = Samples[1]
	local Elapsed = Now - First[1]
	if Handled < 5 or Elapsed < 3 or Handled <= First[2] then
		return nil
	end

	local Seconds = (Total - Handled) * Elapsed / (Handled - First[2])
	if Seconds < 60 then
		return "under a minute left"
	end

	local Minutes = math.round(Seconds / 60)
	if Minutes < 60 then
		return `about {Minutes} min left`
	end

	return `about {Minutes // 60}h {Minutes % 60}m left`
end

local function Why(Reasons : { [string]: number }): string
	local Parts = {}
	for Reason, Count in Reasons do
		table.insert(Parts, { Reason = Reason, Count = Count })
	end

	if #Parts == 0 then
		return "open Silk to see why"
	end

	table.sort(Parts, function(A, B)
		return A.Count > B.Count
	end)

	local Text = {}
	for Index = 1, math.min(#Parts, 3) do
		table.insert(Text, `{Parts[Index].Count}× {string.lower(Parts[Index].Reason)}`)
	end
	return table.concat(Text, ", ")
end

local function Mount(Widget : DockWidgetPluginGui, Plugin : Plugin, Thread : any, Cleaner : any, Version : string)
	local Root = script.Panel:Clone()
	local Body = Root.Body
	local Preview = Root.Preview
	local RowTemplate = Root.Templates.PlaceRow
	local ChipTemplate = Root.Templates.Chip
	local PreviewTemplate = Root.Templates.PreviewRow
	Root.Templates.Parent = nil

	local Palette = Thread:Value(Theme.Current())
	local AssetType = Thread:Value(Setting(Plugin, "AssetType", "Animation"))
	local Sources = Thread:Value(Setting(Plugin, "Sources", DefaultSources))
	local Places = Thread:Value(Setting(Plugin, "Places", {}))
	local Kinds = Thread:Value(Setting(Plugin, "ImageKinds", DefaultKinds))
	local ReviewFirst = Thread:Value(Setting(Plugin, "ReviewFirst", false))
	local Status = Thread:Value({ Connected = false, Ready = false })
	local Stats = Thread:Value({ Ids = 0, Instances = 0, Scripts = 0 })
	local Progress = Thread:Value(0)
	local ProgressLabel = Thread:Value("Ready")
	local ProgressNumbers = Thread:Value("")
	local Message = Thread:Value("")
	local Tone = Thread:Value("Muted")

	local function Say(Text : string, Problem : boolean?)
		Tone:Set(if Problem then "Bad" else "Muted")
		Message:Set(Text)
	end
	local Busy = Thread:Value(false)
	local HoverAll = Thread:Value(false)
	local Overlay = Thread:Value(nil)
	local Shown = Thread:Value(Widget.Enabled)
	local Picked = Thread:Value({})
	local Swapped = Thread:Value({})
	local Chain = Thread:Value("")
	local TargetKey = `Target{game.PlaceId}`
	local Target = Thread:Value(Setting(Plugin, TargetKey, nil))
	local FailedIds = Thread:Value({})
	local Undoable = Thread:Value(0)
	local Phase = Thread:Value({ Step = "", From = "" })

	local function Creator(): (number, boolean)
		local Current = Target:Get()
		if Current then
			return Current.Id, Current.IsGroup
		end

		return Owner()
	end

	local Connection = Link.new(Setting(Plugin, "Port", 38073))
	Cleaner:Add(Connection)

	local Mouse = Plugin:GetMouse()
	local function Pointer(Button : GuiButton, Owner : any)
		Owner:Connect(Button.MouseEnter, function()
			Mouse.Icon = PointingHand
		end)
		Owner:Connect(Button.MouseLeave, function()
			Mouse.Icon = ""
		end)
	end

	local function Bounce(Button : GuiButton, Owner : any)
		local Size = Owner:Value(1)
		local Feel = Owner:Value(Squish)
		local Thickness = Owner:Value(1)
		local Hovered = false
		local Held = false

		local function Update()
			Feel:Set(if Held then Press else Squish)
			Size:Set(if Held then 0.97 elseif Hovered then 1.03 else 1)
			Thickness:Set(if Hovered then 1.6 else 1)
		end

		Owner:Connect(Button.MouseEnter, function()
			Hovered = true
			Update()
		end)
		Owner:Connect(Button.MouseLeave, function()
			Hovered, Held = false, false
			Update()
		end)
		Owner:Connect(Button.MouseButton1Down, function()
			Held = true
			Update()
		end)
		Owner:Connect(Button.MouseButton1Up, function()
			Held = false
			Update()
		end)
		Owner:Configure(Button.Scale) { Scale = Owner:Animation(Size, Feel) }

		local Stroke = Button:FindFirstChild("Stroke")
		if not Stroke then
			return
		end

		Owner:Configure(Stroke) { Thickness = Owner:Animation(Thickness, Hover) }
	end

	local function Color(Key : string, Owner : any?)
		return (Owner or Thread):Do(function(Grab)
			return Grab(Palette)[Key]
		end)
	end

	local function Derived(Compute : (Grab : (any) -> any) -> any)
		local Value = Thread:Value(Compute(function(Source)
			return Source:Get()
		end))
		Thread:Reactive(function(Grab)
			Value:Set(Compute(Grab))
		end)
		return Value
	end

	local function Toggle(Track : GuiButton, IsOn : (any) -> boolean, Flip : () -> ())
		local Hovered = Thread:Value(false)
		local Held = Thread:Value(false)

		Thread:Configure(Track) {
			BackgroundColor3 = Thread:Animation(Derived(function(Grab)
				local Colors = Grab(Palette)
				return if IsOn(Grab) then Colors.Accent else Colors.Line
			end), Tint),
			Activated = Flip,
			MouseEnter = function()
				Hovered:Set(true)
			end,
			MouseLeave = function()
				Hovered:Set(false)
				Held:Set(false)
			end,
			MouseButton1Down = function()
				Held:Set(true)
			end,
			MouseButton1Up = function()
				Held:Set(false)
			end,
		}
		Thread:Configure(Track.Knob) {
			BackgroundColor3 = Thread:Animation(Derived(function(Grab)
				local Colors = Grab(Palette)
				return if IsOn(Grab) then Colors.AccentInk else Colors.Surface
			end), Tint),
			Position = Thread:Animation(Derived(function(Grab)
				return if IsOn(Grab) then UDim2.new(1, -9, 0.5, 0) else UDim2.new(0, 9, 0.5, 0)
			end), Squish),
		}
		Thread:Configure(Track.Knob.Scale) {
			Scale = Thread:Animation(Derived(function(Grab)
				return if Grab(Held) then 0.8 elseif Grab(Hovered) then 1.2 else 1
			end), Derived(function(Grab)
				return if Grab(Held) then Press else Squish
			end)),
		}
	end

	local function Classes(Kind : string): { [string]: boolean }?
		if Kind ~= "Image" then
			return nil
		end

		local Allowed = {}
		for _, Group in ImageKinds do
			if Kinds:Get()[Group.Name] then
				for _, ClassName in Group.Classes do
					Allowed[ClassName] = true
				end
			end
		end
		return Allowed
	end

	local Scanning = false
	local Dirty = false
	local Counts = {}
	local Survey: Scanner.Survey? = nil
	local Kinds: { [number]: string } = {}

	local function ShowCounts()
		local Current = Counts[AssetType:Get()]
		if Current then
			Stats:Set(Current)
		end
	end

	local function Recount()
		if not Survey then
			return
		end

		Counts = Scanner.Count(Survey, Kinds)
		ShowCounts()
	end

	local Refreshing = false
	local function Refresh()
		if Refreshing or not Survey then
			return
		end

		Refreshing = true
		task.spawn(function()
			local Ids = {}
			for Id in Survey.Loose do
				table.insert(Ids, Id)
			end

			for Id, Kind in Connection:Known(Ids) do
				Kinds[Id] = Kind
			end
			Refreshing = false
			Recount()
		end)
	end

	local function Rescan()
		if Scanning then
			Dirty = true
			return
		end

		Scanning = true
		task.spawn(function()
			repeat
				Dirty = false
				local Ok, Result = pcall(Scanner.ScanAll, PlaceRoots(), Sources:Get(), Classes("Image"))
				if Ok then
					Survey = Result
					Recount()
					Refresh()
				else
					warn(`[Silk] Scan failed: {Result}`)
				end
			until not Dirty
			Scanning = false
		end)
	end

	local Pending = false
	local function Changed()
		if Pending or not Widget.Enabled then
			return
		end

		Pending = true
		task.delay(2, function()
			Pending = false
			Rescan()
		end)
	end

	for _, Service in PlaceRoots() do
		Cleaner:Connect(Service.DescendantAdded, Changed)
		Cleaner:Connect(Service.DescendantRemoving, Changed)
	end

	Thread:Configure(Root) {
		BackgroundColor3 = Color("Base"),
	}
	Thread:Configure(Body) {
		Visible = Thread:Do(function(Grab)
			return Grab(Overlay) == nil
		end),
		Position = Thread:Animation(Derived(function(Grab)
			return if Grab(Overlay) == nil and Grab(Shown) then UDim2.new() else Lowered
		end), Enter),
	}

	local Header = Body.Header
	Thread:Configure(Header.Title) { TextColor3 = Color("Text") }
	Thread:Configure(Header.Status.Label) {
		TextColor3 = Color("Muted"),
		Text = Thread:Do(function(Grab)
			local Current = Grab(Status)
			if not Current.Connected then
				return if Current.Problem and string.find(Current.Problem, "HTTP", 1, true) then "Turn on HTTP requests" else "Silk isn't running"
			end
			if not Current.Ready then
				return "Silk needs setup"
			end
			return if Current.User then `Connected as {Current.User}` else "Connected"
		end),
	}
	Thread:Configure(Header.Status.Dot) {
		BackgroundColor3 = Thread:Do(function(Grab)
			local Current, Colors = Grab(Status), Grab(Palette)
			return if not Current.Connected then Colors.Bad elseif not Current.Ready then Colors.Wait else Colors.Ok
		end),
	}

	local Switch = Body.Switch
	Thread:Configure(Switch) { BackgroundColor3 = Color("Surface") }
	Thread:Configure(Switch.Highlight) {
		BackgroundColor3 = Color("Raised"),
		Position = Thread:Animation(Derived(function(Grab)
			local Index = table.find(AssetTypes, Grab(AssetType)) or 1
			return UDim2.new((Index - 1) / #AssetTypes, 2, 0, 2)
		end), Hover),
	}

	for _, Name in AssetTypes do
		Thread:Configure(Switch[Name]) {
			TextColor3 = Thread:Do(function(Grab)
				local Colors = Grab(Palette)
				return if Grab(AssetType) == Name then Colors.Text else Colors.Muted
			end),
			Activated = function()
				if Busy:Get() or Overlay:Get() or AssetType:Get() == Name then
					return
				end

				AssetType:Set(Name)
				Plugin:SetSetting("AssetType", Name)
				ShowCounts()
			end,
		}
	end

	Thread:Configure(Body.Kinds) {
		Visible = Thread:Do(function(Grab)
			return Grab(AssetType) == "Image"
		end),
	}

	for Index, Group in ImageKinds do
		local Chip = ChipTemplate:Clone()
		Chip.Name = Group.Name
		Chip.LayoutOrder = Index
		Thread:Add(Chip)

		local function On(Grab)
			return Grab(Kinds)[Group.Name] == true
		end

		Thread:Configure(Chip) {
			Text = Group.Name,
			BackgroundColor3 = Thread:Do(function(Grab)
				local Colors = Grab(Palette)
				return if On(Grab) then Colors.Accent else Colors.Surface
			end),
			TextColor3 = Thread:Do(function(Grab)
				local Colors = Grab(Palette)
				return if On(Grab) then Colors.AccentInk else Colors.Muted
			end),
			Activated = function()
				if Busy:Get() then
					return
				end

				local Next = table.clone(Kinds:Get())
				Next[Group.Name] = not Next[Group.Name]
				Kinds:Set(Next)
				Plugin:SetSetting("ImageKinds", Next)
				Rescan()
			end,
		}
		Thread:Configure(Chip.Stroke) { Color = Color("Line") }
		Chip.Parent = Body.Kinds
	end

	local Captions = { Ids = "Ids", Instances = "Instances", Scripts = "Scripts" }
	for TileName, Key in Captions do
		local Tile = Body.Counts[TileName]
		Thread:Configure(Tile) { BackgroundColor3 = Color("Surface") }
		Thread:Configure(Tile.Caption) { TextColor3 = Color("Muted") }
		Thread:Configure(Tile.Value) {
			TextColor3 = Color("Text"),
			Text = Thread:Do(function(Grab)
				return tostring(Grab(Stats)[Key])
			end),
		}
	end

	Thread:Configure(Body.Sources.Caption) { TextColor3 = Color("Faint") }
	for _, Name in SourceNames do
		local Row = Body.Sources[Name]

		Thread:Configure(Row.Label) { TextColor3 = Color("Text") }
		Toggle(Row.Track, function(Grab)
			return Grab(Sources)[Name] == true
		end, function()
			local Next = table.clone(Sources:Get())
			Next[Name] = not Next[Name]
			Sources:Set(Next)
			Plugin:SetSetting("Sources", Next)
			Rescan()
		end)
	end

	local ReviewRow = Body.Sources.Review
	Thread:Configure(ReviewRow.Label) { TextColor3 = Color("Text") }
	Toggle(ReviewRow.Track, function(Grab)
		return Grab(ReviewFirst)
	end, function()
		local Next = not ReviewFirst:Get()
		ReviewFirst:Set(Next)
		Plugin:SetSetting("ReviewFirst", Next)
	end)

	local PlacesFrame = Body.Places
	local Input = PlacesFrame.Input
	Thread:Configure(PlacesFrame.Caption) { TextColor3 = Color("Faint") }
	Thread:Configure(PlacesFrame.Empty) {
		TextColor3 = Color("Faint"),
		Visible = Thread:Do(function(Grab)
			return #Grab(Places) == 0
		end),
	}
	Thread:Configure(Input) { BackgroundColor3 = Color("Surface") }
	Thread:Configure(Input.Stroke) { Color = Color("Line") }
	Thread:Configure(Input.Box) { TextColor3 = Color("Text"), PlaceholderColor3 = Color("Faint") }

	local function SavePlaces(List : { any })
		Places:Set(List)
		Plugin:SetSetting("Places", List)
	end

	local function AddPlace()
		local Id = tonumber(Input.Box.Text)
		Input.Box.Text = ""
		if not Id then
			return
		end

		Say("")
		for _, Place in Places:Get() do
			if Place.Id == Id then
				Say("That place is already in the list.")
				return
			end
		end

		local Ok, Info = pcall(MarketplaceService.GetProductInfoAsync, MarketplaceService, Id)
		if not Ok or Info.AssetTypeId ~= 9 then
			Say("That isn't a place id.", true)
			return
		end

		local Next = table.clone(Places:Get())
		table.insert(Next, { Id = Id, Name = Info.Name })
		SavePlaces(Next)
		Say(`Added {Info.Name}.`)
	end

	Thread:Configure(Input.Add) {
		BackgroundColor3 = Color("Raised"),
		TextColor3 = Color("Text"),
		Activated = AddPlace,
	}
	Cleaner:Connect(Input.Box.FocusLost, function(EnterPressed : boolean)
		if EnterPressed then
			AddPlace()
		end
	end)
	Cleaner:Connect(Input.Box:GetPropertyChangedSignal("Text"), function()
		local Digits = string.gsub(Input.Box.Text, "%D", "")
		if Digits ~= Input.Box.Text then
			Input.Box.Text = Digits
		end
	end)

	local RowThread = Thread:Extend()
	Thread:Reactive(function(Grab)
		local List = Grab(Places)
		RowThread:Destroy()
		RowThread = Thread:Extend()

		for Index, Place in List do
			local Row = RowTemplate:Clone()
			Row.LayoutOrder = Index
			RowThread:Add(Row)
			RowThread:Configure(Row.Label) {
				Text = `{Place.Name} ({Place.Id})`,
				TextColor3 = Color("Text", RowThread),
			}
			RowThread:Configure(Row.Delete) {
				TextColor3 = Color("Muted", RowThread),
				Activated = function()
					local Next = table.clone(Places:Get())
					table.remove(Next, table.find(Next, Place) or Index)
					SavePlaces(Next)
				end,
			}
			Pointer(Row.Delete, RowThread)
			Row.Parent = PlacesFrame.List
		end
	end)

	local function PlaceIds(): { number }
		local Ids = {}
		for _, Place in Places:Get() do
			table.insert(Ids, Place.Id)
		end
		return Ids
	end

	local Starting = false
	local SwappedList: { Instance } = {}
	local SwappedSeen: { [Instance]: boolean } = {}

	local function ResetSwapped()
		SwappedList, SwappedSeen = {}, {}
		Swapped:Set({})
	end

	type Entry = { Found: Scanner.Found, Kind: string, Pairs: { Swapper.Pair } }
	local History: { Entry } = {}

	local function Fresh()
		ResetSwapped()
		table.clear(History)
		Undoable:Set(0)
	end

	local function Track(Found : Scanner.Found, Pairs : { Swapper.Pair })
		for _, Pair in Pairs do
			for _, Item in Found[Pair.OldId] or {} do
				if not SwappedSeen[Item] then
					SwappedSeen[Item] = true
					table.insert(SwappedList, Item)
				end
			end
		end
	end

	local function Begin(Found : Scanner.Found, Ids : { number }, Kind : string, OnDone : ((number) -> ())?, Held : { number }?)
		if Busy:Get() or Starting then
			return
		end

		Starting = true
		local From = if Phase:Get().From ~= "" then Phase:Get().From else "All"
		Phase:Set({ Step = "Starting", From = From })
		ProgressLabel:Set("Starting")
		local CreatorId, IsGroup = Creator()
		if CreatorId == 0 then
			Starting = false
			Phase:Set({ Step = "", From = "" })
			ProgressLabel:Set("Ready")
			Chain:Set("")
			Say("Couldn't tell who owns this place. Try again in a moment.", true)
			return
		end

		local Started, RunIdOrReason = Connection:Start({
			assetType = Kind,
			ids = Ids,
			placeId = game.PlaceId,
			creatorId = CreatorId,
			isGroup = IsGroup,
			placeIds = PlaceIds(),
			pluginVersion = Version,
			deferIds = Held or {},
		})
		Starting = false
		Phase:Set({ Step = "", From = "" })
		if not Started then
			ProgressLabel:Set("Ready")
			Chain:Set("")
			Say(RunIdOrReason, true)
			return
		end

		local Waiting = if Held and #Held > 0 then ` {#Held} more sounds wait in Silk until your quota resets.` else ""
		if #Ids == 0 then
			Chain:Set("")
			ProgressLabel:Set("Ready")
			Say(`Saved {#(Held or {})} sounds in Silk. Upload them from Silk's dashboard after your quota resets.`)
			if OnDone then
				OnDone(0)
			end
			return
		end

		Busy:Set(true)
		FailedIds:Set({})
		Progress:Set(0)
		ProgressLabel:Set("Reuploading")
		ProgressNumbers:Set(`0 / {#Ids}`)
		Say(`Sent {#Ids} ids to Silk. New ids are swapped in as they finish.{Waiting}`)

		local Record: Entry = { Found = Found, Kind = Kind, Pairs = {} }
		table.insert(History, Record)
		local Swaps = 0
		local Samples = {}
		Connection:Follow(RunIdOrReason, function(Update)
			if #Update.Pairs > 0 then
				table.move(Update.Pairs, 1, #Update.Pairs, #Record.Pairs + 1, Record.Pairs)
				Undoable:Set(Undoable:Get() + #Update.Pairs)

				local Changed, Problems = Swapper.Swap(Found, Kind, Update.Pairs)
				Swaps += Changed
				Track(Found, Update.Pairs)
				for _, Problem in Problems do
					warn(`Silk couldn't swap {Problem}`)
				end
			end

			local Left = nil
			if Update.Total > 0 then
				Progress:Set(Update.Handled / Update.Total)
				ProgressNumbers:Set(`{Update.Handled} / {Update.Total}`)
				Left = TimeLeft(Samples, Update.Handled, Update.Total)
			end

			local Doing = if Chain:Get() ~= "" then `Reuploading {Chain:Get()}` else "Reuploading"
			ProgressLabel:Set(if Update.State == "Paused" then `Paused: {Update.Reason or "check Silk"}` elseif Left then `{Doing}, {Left}` else Doing)

			if not Update.Done then
				return
			end

			Busy:Set(false)
			Swapped:Set(table.clone(SwappedList))
			Rescan()
			if Update.State == "Lost" then
				Chain:Set("")
				ProgressLabel:Set("Stopped")
				Say(`Lost track of this run: {Update.Reason}. Swapped {Swaps} instances before that.`, true)
				return
			end

			FailedIds:Set(Update.FailedIds)
			ProgressLabel:Set(if Update.State == "Cancelled" then "Cancelled" else "Done")
			if Update.Failed > 0 then
				Say(`Updated {Swaps} instances. {Update.Failed} failed: {Why(Update.Reasons)}.{Waiting}`, true)
			else
				Say(`Updated {Swaps} instances.{Waiting}`)
			end

			if Update.State == "Cancelled" then
				Chain:Set("")
				return
			end

			if OnDone then
				OnDone(Swaps)
			end
		end)
	end

	local LastFound: Scanner.Found = {}
	local LastKind = "Animation"

	type Plan = { Found: Scanner.Found, Kind: string, Ids: { number }, Statuses: { [number]: string }, QuotaLeft: number?, Skipped: number }

	local function Send(Current : Plan, Ids : { number }, OnDone : ((number) -> ())?, Held : { number }?)
		if #Ids == 0 and not (Held and #Held > 0) then
			if OnDone then
				OnDone(0)
			end
			return
		end

		LastFound, LastKind = Current.Found, Current.Kind
		Begin(Current.Found, Ids, Current.Kind, OnDone, Held)
		if Busy:Get() and Current.Skipped > 0 then
			Say(`Sent {#Ids} {Words[Current.Kind]} to Silk. Skipped {Current.Skipped} that are already yours.`)
		end
	end

	local function NewIds(Current : Plan): number
		local Count = 0
		for _, Id in Current.Ids do
			Count += if Current.Statuses[Id] == "upload" then 1 else 0
		end
		return Count
	end

	local function Trim(Current : Plan): ({ number }, { number })
		local Kept = {}
		local Held = {}
		local Room = Current.QuotaLeft or 0
		for _, Id in Current.Ids do
			if Current.Statuses[Id] ~= "upload" then
				table.insert(Kept, Id)
			elseif Room > 0 then
				Room -= 1
				table.insert(Kept, Id)
			else
				table.insert(Held, Id)
			end
		end
		return Kept, Held
	end

	local function Launch(Current : Plan, OnDone : ((number) -> ())?)
		local New = NewIds(Current)
		if Current.Kind == "Sound" and Current.QuotaLeft and New > Current.QuotaLeft then
			Overlay:Set({ Mode = "Quota", Plan = Current, New = New, OnDone = OnDone })
			return
		end

		Send(Current, Current.Ids, OnDone)
	end

	local function Prepare(Roots : { Instance }, Kind : string, OnDone : ((number) -> ())?)
		if game.PlaceId == 0 then
			Chain:Set("")
			Say("Publish this place first. Silk needs to know who owns it.", true)
			return
		end

		local Found = Scanner.Scan(Kind, Roots, Sources:Get(), Classes(Kind))
		local Ids = {}
		for Id in Found do
			table.insert(Ids, Id)
		end

		if #Ids == 0 then
			if OnDone then
				OnDone(0)
				return
			end

			Say(`No {string.lower(Kind)} ids found.`)
			return
		end

		local CreatorId, IsGroup = Creator()
		Phase:Set({ Step = "Checking", From = Phase:Get().From })
		ProgressLabel:Set(`Checking {#Ids} {Words[Kind]}`)
		Say("Asking Roblox what each id is. The first check of a place takes longest, after that Silk remembers.")

		local Ok, ItemsOrReason, QuotaLeft = Connection:Check({
			assetType = Kind,
			ids = Ids,
			placeId = game.PlaceId,
			creatorId = CreatorId,
			isGroup = IsGroup,
			pluginVersion = Version,
		}, function(Checked : number, Total : number)
			Progress:Set(Checked / Total)
			ProgressLabel:Set(`Checking {Words[Kind]}`)
			ProgressNumbers:Set(`{Checked} / {Total}`)
		end)
		Progress:Set(0)
		ProgressNumbers:Set("")
		Refresh()
		if not Ok then
			Chain:Set("")
			Say(ItemsOrReason, true)
			return
		end

		local Choice = {}
		local Chosen = {}
		local Statuses = {}
		local Kept = {}
		local Instances = 0
		local Skipped = 0
		for _, Item in ItemsOrReason do
			if not Matching[Item.Status] then
				continue
			end

			table.insert(Kept, Item)
			Instances += #Found[Item.Id]
			Statuses[Item.Id] = Item.Status
			Choice[Item.Id] = Wanted[Item.Status] == true
			if Choice[Item.Id] then
				table.insert(Chosen, Item.Id)
			else
				Skipped += 1
			end
		end

		local Other = #ItemsOrReason - #Kept
		Say("")
		if #Kept == 0 and not OnDone then
			Say(`No {Words[Kind]} found. The {Other} other ids in this place aren't {Words[Kind]}.`)
			return
		end

		if #Chosen == 0 and not OnDone then
			Say(`Nothing to reupload. All {Skipped} {Words[Kind]} are already yours.`)
			return
		end

		if ReviewFirst:Get() and not OnDone then
			Picked:Set(Choice)
			Overlay:Set({ Mode = "Review", Found = Found, Kind = Kind, Items = Kept, Instances = Instances, Other = Other, Statuses = Statuses, QuotaLeft = QuotaLeft })
			return
		end

		Launch({ Found = Found, Kind = Kind, Ids = Chosen, Statuses = Statuses, QuotaLeft = QuotaLeft, Skipped = Skipped }, OnDone)
	end

	local function Idle(): boolean
		return not Busy:Get() and not Starting and Overlay:Get() == nil and Phase:Get().Step == ""
	end

	local function Settle()
		Phase:Set({ Step = "", From = "" })
		if not Busy:Get() then
			ProgressLabel:Set("Ready")
		end
	end

	local function Reupload(Roots : { Instance }, From : string)
		if not Idle() then
			return
		end

		Fresh()
		Phase:Set({ Step = "Scanning", From = From })
		ProgressLabel:Set("Scanning")
		local Ok, Err = pcall(Prepare, Roots, AssetType:Get())
		Settle()

		if not Ok then
			warn(`[Silk] Reupload failed: {Err}`)
			Say(`Something went wrong: {Err}. The details are in the Output window.`, true)
		end
	end

	local function Everything()
		if not Idle() then
			return
		end

		Fresh()
		local Totals = {}

		local function Step(Index : number)
			local Kind = AssetTypes[Index]
			if not Kind then
				Chain:Set("")
				local Parts = {}
				local Sum = 0
				for _, Name in AssetTypes do
					local Count = Totals[Name] or 0
					if Count > 0 then
						Sum += Count
						table.insert(Parts, `{Words[Name]} {Count}`)
					end
				end
				Phase:Set({ Step = "", From = "" })
				ProgressLabel:Set("Done")
				Say(if Sum == 0 then "Nothing new to reupload in this place." else `Finished everything. Updated {Sum} instances ({table.concat(Parts, ", ")}).`)
				return
			end

			Chain:Set(Words[Kind])
			Phase:Set({ Step = `Scanning {Words[Kind]}`, From = "Everything" })
			ProgressLabel:Set(`Scanning {Words[Kind]}`)
			local Ok, Err = pcall(Prepare, PlaceRoots(), Kind, function(Count : number)
				Totals[Kind] = Count
				Step(Index + 1)
			end)

			if Phase:Get().From == "Everything" and not Busy:Get() then
				Settle()
			end

			if not Ok then
				Chain:Set("")
				warn(`[Silk] Reupload everything failed: {Err}`)
				Say(`Something went wrong: {Err}. The details are in the Output window.`, true)
			end
		end

		Step(1)
	end

	local function SetTarget(Choice : Link.Target?)
		local Saved = if Choice then { Id = Choice.Id, Name = Choice.Name, IsGroup = Choice.IsGroup } else nil
		Target:Set(Saved)
		Plugin:SetSetting(TargetKey, Saved)
		Overlay:Set(nil)
		Say(if Saved then `New uploads go to {Saved.Name}.` else "New uploads go to whoever owns this place.")
	end

	local function OpenTargets()
		if not Idle() then
			return
		end

		Say("Loading your groups…")
		local Ok, Result = Connection:Targets()
		if not Ok then
			Say(Result, true)
			return
		end

		Say("")
		Overlay:Set({ Mode = "Targets", Targets = Result })
	end

	local function PickedIds(): { number }
		local Ids = {}
		for Id, On in Picked:Get() do
			if On then
				table.insert(Ids, Id)
			end
		end
		return Ids
	end

	local function SetAll(On : boolean)
		local Next = {}
		for Id in Picked:Get() do
			Next[Id] = On
		end
		Picked:Set(Next)
	end

	local function Mode(Grab : (any) -> any): string?
		local Current = Grab(Overlay)
		return Current and Current.Mode
	end

	Thread:Configure(Preview) {
		BackgroundColor3 = Color("Base"),
		Visible = Thread:Do(function(Grab)
			return Grab(Overlay) ~= nil
		end),
		Position = Thread:Animation(Derived(function(Grab)
			return if Grab(Overlay) ~= nil then UDim2.new() else Lowered
		end), Enter),
	}
	Thread:Configure(Preview.Back) {
		TextColor3 = Color("Muted"),
		Text = Thread:Do(function(Grab)
			return if Mode(Grab) == "Quota" then "‹  Cancel" else "‹  Back"
		end),
		Activated = function()
			local Current = Overlay:Get()
			Overlay:Set(nil)
			if Current and Current.Mode == "Quota" then
				Chain:Set("")
				Say("Cancelled. No sounds were uploaded.")
			end
		end,
	}
	Thread:Configure(Preview.Title) {
		TextColor3 = Color("Text"),
		Text = Thread:Do(function(Grab)
			return Titles[Mode(Grab) or "Review"]
		end),
	}
	Thread:Configure(Preview.Summary) {
		TextColor3 = Color("Muted"),
		Text = Thread:Do(function(Grab)
			local Current = Grab(Overlay)
			if not Current then
				return ""
			end

			if Current.Mode == "Targets" then
				return "Pick who owns the new uploads. Silk remembers this for this place."
			end

			if Current.Mode == "Quota" then
				local Left = Current.Plan.QuotaLeft
				if Left == 0 then
					return `This run has {Current.New} new sounds but you're out of sound uploads this month. Silk can keep them and upload them after your quota resets.`
				end
				return `This run has {Current.New} new sounds but you have {Left} uploads left this month. Silk uploads the first {Left} and keeps the other {Current.New - Left} for after your quota resets.`
			end

			if Current.Mode == "Swapped" then
				local Shown = if #Current.Items > MaxRows then ` Showing the first {MaxRows}.` else ""
				return `{#Current.Items} instances got new ids. Click one to select it.{Shown}`
			end

			local Left = if Current.Other > 0 then ` Left out {Current.Other} ids that aren't {Words[Current.Kind]}.` else ""
			local Capped = if #Current.Items > MaxRows then ` Showing the first {MaxRows}, the rest are still included.` else ""
			return `{#Current.Items} {Words[Current.Kind]} in {Current.Instances} instances. Ones you already own start unchecked.{Left}{Capped}`
		end),
	}
	Thread:Configure(Preview.Tools) {
		Visible = Thread:Do(function(Grab)
			return Mode(Grab) == "Review"
		end),
	}
	Thread:Configure(Preview.Tools.All) {
		TextColor3 = Color("Text"),
		Activated = function()
			SetAll(true)
		end,
	}
	Thread:Configure(Preview.Tools.None) {
		TextColor3 = Color("Text"),
		Activated = function()
			SetAll(false)
		end,
	}
	Thread:Configure(Preview.Go) {
		BackgroundColor3 = Color("Accent"),
		TextColor3 = Color("AccentInk"),
		Visible = Thread:Do(function(Grab)
			return Mode(Grab) ~= "Targets"
		end),
		Text = Thread:Do(function(Grab)
			local Current = Grab(Overlay)
			if not Current then
				return ""
			end

			if Current.Mode == "Quota" then
				local Kept = Trim(Current.Plan)
				return if #Kept == 0 then "Save for after the reset" else `Upload {#Kept}`
			end

			if Current.Mode == "Swapped" then
				return "Select all"
			end

			local Count = 0
			for _, On in Grab(Picked) do
				Count += if On then 1 else 0
			end
			return if Count == 0 then "Nothing selected" else `Reupload {Count}`
		end),
		Activated = function()
			local Current = Overlay:Get()
			if not Current then
				return
			end

			if Current.Mode == "Swapped" then
				Selection:Set(Current.Items)
				return
			end

			if Current.Mode == "Quota" then
				local Ids, Held = Trim(Current.Plan)
				Overlay:Set(nil)
				Send(Current.Plan, Ids, Current.OnDone, Held)
				return
			end

			local Ids = PickedIds()
			if #Ids == 0 then
				return
			end

			Overlay:Set(nil)
			Fresh()
			Launch({ Found = Current.Found, Kind = Current.Kind, Ids = Ids, Statuses = Current.Statuses, QuotaLeft = Current.QuotaLeft, Skipped = 0 })
		end,
	}

	local function Rows(Current : any): { any }
		local List = {}
		if Current.Mode == "Review" then
			for Index, Item in Current.Items do
				if Index > MaxRows then
					break
				end

				table.insert(List, {
					Label = if Item.Name ~= "" then Item.Name else "Unknown",
					Sub = tostring(Item.Id),
					Tag = Tags[Item.Status] or Item.Status,
					Strong = Wanted[Item.Status] == true,
					On = function(Get)
						return Get(Picked)[Item.Id] == true
					end,
					Activate = function()
						local Next = table.clone(Picked:Get())
						Next[Item.Id] = not Next[Item.Id]
						Picked:Set(Next)
					end,
				})
			end
		elseif Current.Mode == "Targets" then
			table.insert(List, {
				Label = "This place's owner",
				Sub = "Default",
				Tag = "",
				Strong = true,
				On = function(Get)
					return Get(Target) == nil
				end,
				Activate = function()
					SetTarget(nil)
				end,
			})
			for Index, Choice in Current.Targets do
				table.insert(List, {
					Label = Choice.Name,
					Sub = if Choice.IsGroup then `Group {Choice.Id}` else `User {Choice.Id}`,
					Tag = if Index == 1 then "You" else "Group",
					Strong = true,
					On = function(Get)
						local Saved = Get(Target)
						return Saved ~= nil and Saved.Id == Choice.Id and Saved.IsGroup == Choice.IsGroup
					end,
					Activate = function()
						SetTarget(Choice)
					end,
				})
			end
		elseif Current.Mode == "Swapped" then
			for Index, Item in Current.Items do
				if Index > MaxRows then
					break
				end

				table.insert(List, {
					Label = Item.Name,
					Sub = Item:GetFullName(),
					Tag = Item.ClassName,
					Strong = true,
					Activate = function()
						Selection:Set({ Item })
					end,
				})
			end
		end
		return List
	end

	local PreviewThread = Thread:Extend()
	Thread:Reactive(function(Grab)
		local Current = Grab(Overlay)
		PreviewThread:Destroy()
		PreviewThread = Thread:Extend()
		if not Current then
			return
		end

		for Index, Item in Rows(Current) do
			local Row = PreviewTemplate:Clone()
			local Hit = Row.Button
			Row.LayoutOrder = Index
			PreviewThread:Add(Row)

			local function On(Get)
				return if Item.On then Item.On(Get) else true
			end
			local Inset = if Item.On then 26 else 2
			local Delay = math.min(Index, 24) * Stagger

			PreviewThread:Configure(Hit) { Activated = Item.Activate }
			PreviewThread:Configure(Hit.Scale) { Scale = PreviewThread:Animation(1, Pop, { From = 0.88, FirstDelayTime = Delay }) }
			PreviewThread:Configure(Hit.Check) {
				Visible = Item.On ~= nil,
				BackgroundColor3 = PreviewThread:Do(function(Get)
					local Colors = Get(Palette)
					return if On(Get) then Colors.Accent else Colors.Surface
				end),
			}
			PreviewThread:Configure(Hit.Check.Stroke) { Color = Color("Line", PreviewThread) }
			PreviewThread:Configure(Hit.Check.Tick) {
				TextColor3 = Color("AccentInk", PreviewThread),
				Visible = PreviewThread:Do(On),
			}
			PreviewThread:Configure(Hit.Label) {
				Text = Item.Label,
				Position = UDim2.new(0, Inset, 0, 1),
				TextTransparency = PreviewThread:Animation(0, Fade, { From = 1, FirstDelayTime = Delay }),
				TextColor3 = PreviewThread:Do(function(Get)
					local Colors = Get(Palette)
					return if On(Get) then Colors.Text else Colors.Faint
				end),
			}
			PreviewThread:Configure(Hit.Id) {
				Text = Item.Sub,
				Position = UDim2.new(0, Inset, 0, 16),
				TextTransparency = PreviewThread:Animation(0, Fade, { From = 1, FirstDelayTime = Delay }),
				TextColor3 = Color("Faint", PreviewThread),
			}
			PreviewThread:Configure(Hit.Tag) {
				Text = Item.Tag,
				TextTransparency = PreviewThread:Animation(0, Fade, { From = 1, FirstDelayTime = Delay }),
				TextColor3 = Color(if Item.Strong then "Text" else "Muted", PreviewThread),
			}
			Pointer(Hit, PreviewThread)
			Row.Parent = Preview.List
		end
	end)

	Thread:Configure(Body.Retry) {
		Visible = Thread:Do(function(Grab)
			return not Grab(Busy) and Grab(Phase).Step == "" and #Grab(FailedIds) > 0
		end),
	}
	Thread:Configure(Body.Retry.Button) {
		BackgroundColor3 = Color("Base"),
		TextColor3 = Color("Text"),
		Text = Thread:Do(function(Grab)
			return `Retry {#Grab(FailedIds)} failed`
		end),
		Activated = function()
			local Ids = FailedIds:Get()
			if Busy:Get() or #Ids == 0 then
				return
			end

			ResetSwapped()
			Begin(LastFound, Ids, LastKind)
		end,
	}
	Thread:Configure(Body.Retry.Button.Stroke) { Color = Color("Line") }

	local function Undo()
		if Busy:Get() or Undoable:Get() == 0 then
			return
		end

		local Changed = 0
		for Index = #History, 1, -1 do
			local Record = History[Index]
			local Found = {}
			local Reversed = {}
			for _, Pair in Record.Pairs do
				Found[Pair.NewId] = Record.Found[Pair.OldId]
				table.insert(Reversed, { OldId = Pair.NewId, NewId = Pair.OldId })
			end

			local Count, Problems = Swapper.Swap(Found, Record.Kind, Reversed)
			Changed += Count
			for _, Problem in Problems do
				warn(`Silk couldn't undo {Problem}`)
			end
		end

		table.clear(History)
		Undoable:Set(0)
		FailedIds:Set({})
		ResetSwapped()
		Rescan()
		Say(`Put the old ids back on {Changed} instances.`)
	end

	Thread:Configure(Body.Undo) {
		Visible = Thread:Do(function(Grab)
			return not Grab(Busy) and Grab(Phase).Step == "" and Grab(Undoable) > 0
		end),
	}
	Thread:Configure(Body.Undo.Button) {
		BackgroundColor3 = Color("Base"),
		TextColor3 = Color("Text"),
		Activated = Undo,
	}
	Thread:Configure(Body.Undo.Button.Stroke) { Color = Color("Line") }

	Thread:Configure(Body.Swapped) {
		Visible = Thread:Do(function(Grab)
			return not Grab(Busy) and Grab(Phase).Step == "" and #Grab(Swapped) > 0
		end),
	}
	Thread:Configure(Body.Swapped.Button) {
		BackgroundColor3 = Color("Base"),
		TextColor3 = Color("Text"),
		Text = Thread:Do(function(Grab)
			return `Show {#Grab(Swapped)} swapped`
		end),
		Activated = function()
			local Alive = {}
			for _, Item in Swapped:Get() do
				if Item.Parent then
					table.insert(Alive, Item)
				end
			end
			if #Alive == 0 or not Idle() then
				return
			end

			Overlay:Set({ Mode = "Swapped", Items = Alive })
		end,
	}
	Thread:Configure(Body.Swapped.Button.Stroke) { Color = Color("Line") }

	local TargetRow = Body.Target.Button
	Thread:Configure(TargetRow) { BackgroundColor3 = Color("Surface"), Activated = OpenTargets }
	Thread:Configure(TargetRow.Stroke) { Color = Color("Line") }
	Thread:Configure(TargetRow.Label) { TextColor3 = Color("Muted") }
	Thread:Configure(TargetRow.Value) {
		TextColor3 = Color("Text"),
		Text = Thread:Do(function(Grab)
			local Saved = Grab(Target)
			return `{if Saved then Saved.Name else "This place's owner"}  ›`
		end),
	}

	Thread:Configure(Body.Everything.Button) {
		BackgroundColor3 = Color("Base"),
		TextColor3 = Color("Text"),
		Text = Thread:Do(function(Grab)
			local Current = Grab(Phase)
			if Current.From == "Everything" then
				return `{Current.Step}…`
			end
			if Grab(Busy) and Grab(Chain) ~= "" then
				return `Reuploading {Grab(Chain)}…`
			end
			return "Reupload everything"
		end),
		Activated = Everything,
	}
	Thread:Configure(Body.Everything.Button.Stroke) { Color = Color("Line") }

	local Actions = Body.Actions
	Thread:Configure(Actions.All) {
		BackgroundColor3 = Thread:Animation(Derived(function(Grab)
			local Colors = Grab(Palette)
			return if Grab(HoverAll) then Colors.Accent:Lerp(Colors.Text, 0.15) else Colors.Accent
		end), Glide),
		TextColor3 = Color("AccentInk"),
		Text = Thread:Do(function(Grab)
			local Current = Grab(Phase)
			if Grab(Busy) then
				return "Reuploading…"
			end
			return if Current.From == "All" then `{Current.Step}…` else "Reupload all"
		end),
		MouseEnter = function()
			HoverAll:Set(true)
		end,
		MouseLeave = function()
			HoverAll:Set(false)
		end,
		Activated = function()
			Reupload(PlaceRoots(), "All")
		end,
	}
	Thread:Configure(Actions.Selected) {
		BackgroundColor3 = Color("Base"),
		TextColor3 = Color("Text"),
		Text = Thread:Do(function(Grab)
			local Current = Grab(Phase)
			return if Current.From == "Selected" then `{Current.Step}…` else "Reupload selected"
		end),
		Activated = function()
			local Chosen = Selection:Get()
			if #Chosen == 0 then
				Say("Select something in the Explorer first.")
				return
			end
			Reupload(Chosen, "Selected")
		end,
	}
	Thread:Configure(Actions.Selected.Stroke) { Color = Color("Line") }

	local Bar = Body.Progress
	Thread:Configure(Bar.Label) { TextColor3 = Color("Muted"), Text = ProgressLabel }
	Thread:Configure(Bar.Numbers) { TextColor3 = Color("Text"), Text = ProgressNumbers }
	Thread:Configure(Bar.Track) { BackgroundColor3 = Color("Line") }
	Thread:Configure(Bar.Track.Fill) {
		BackgroundColor3 = Color("Accent"),
		Size = Thread:Animation(Derived(function(Grab)
			return UDim2.new(Grab(Progress), 0, 1, 0)
		end), Glide),
	}
	Thread:Configure(Bar.Track.Fill.Sheen) {
		Color = Thread:Do(function(Grab)
			local Colors = Grab(Palette)
			return ColorSequence.new({
				ColorSequenceKeypoint.new(0, Colors.SheenA),
				ColorSequenceKeypoint.new(0.5, Colors.SheenB),
				ColorSequenceKeypoint.new(1, Colors.SheenC),
			})
		end),
	}

	local MessageAlpha = Thread:Value(0)
	local MessageFlip = false
	Thread:Reactive(function(Grab)
		Grab(Message)
		MessageFlip = not MessageFlip
		MessageAlpha:Set(if MessageFlip then 0.001 else 0)
	end)
	Thread:Configure(Body.Message) {
		TextColor3 = Thread:Do(function(Grab)
			return Grab(Palette)[Grab(Tone)]
		end),
		Text = Message,
		TextTransparency = Thread:Animation(MessageAlpha, Fade, { AlwaysFrom = 1 }),
	}

	Thread:Reactive(function(Grab)
		if not Grab(Busy) then
			Widget.Title = "Silk"
			return
		end

		Widget.Title = `Silk · {math.floor(Grab(Progress) * 100)}%`
	end)

	Cleaner:Connect(RunService.PreRender, function()
		if Busy:Get() then
			Bar.Track.Fill.Sheen.Offset = Vector2.new((os.clock() * 0.35) % 2 - 1, 0)
		end
	end)

	Cleaner:Connect(settings().Studio.ThemeChanged, function()
		Palette:Set(Theme.Current())
	end)

	Cleaner:Connect(Widget:GetPropertyChangedSignal("Enabled"), function()
		Shown:Set(Widget.Enabled)
		if Widget.Enabled then
			Rescan()
		end
	end)

	Connection:Watch(function(Current)
		Status:Set(Current)
	end)

	for _, Item in Root:GetDescendants() do
		if Item:IsA("GuiButton") then
			Pointer(Item, Cleaner)
		end

		if Item:IsA("GuiButton") and Item:FindFirstChild("Scale") then
			Bounce(Item, Thread)
		end
	end

	Root.Parent = Widget
	Rescan()
end

return table.freeze({
	Mount = Mount,
})
