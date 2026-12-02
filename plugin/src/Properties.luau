local Sky = { "SkyboxBk", "SkyboxDn", "SkyboxFt", "SkyboxLf", "SkyboxRt", "SkyboxUp", "SunTextureId", "MoonTextureId" }

return table.freeze({
	Animation = {
		Animation = { "AnimationId" },
	},
	Sound = {
		Sound = { "SoundId" },
	},
	Mesh = {
		MeshPart = { "MeshId" },
		SpecialMesh = { "MeshId" },
		FileMesh = { "MeshId" },
		CharacterMesh = { "MeshId" },
	},
	Image = {
		Decal = { "Texture" },
		Texture = { "Texture" },
		ImageLabel = { "Image" },
		ImageButton = { "Image" },
		ParticleEmitter = { "Texture" },
		Beam = { "Texture" },
		Trail = { "Texture" },
		MeshPart = { "TextureID" },
		SpecialMesh = { "TextureId" },
		FileMesh = { "TextureId" },
		Sky = Sky,
	},
})
