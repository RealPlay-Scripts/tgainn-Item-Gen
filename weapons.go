package main

import "strings"

// GTA V ammo types of the base-game weapons (used when the source file has
// no AMMO_ type, e.g. ox_inventory which uses ammo item names instead).
var weaponAmmo = map[string]string{}

func init() {
	add := func(ammo string, names ...string) {
		for _, n := range names {
			weaponAmmo["weapon_"+n] = ammo
		}
	}
	add("AMMO_PISTOL", "pistol", "pistol_mk2", "combatpistol", "appistol", "pistol50", "snspistol", "snspistol_mk2",
		"heavypistol", "vintagepistol", "marksmanpistol", "revolver", "revolver_mk2", "doubleaction", "ceramicpistol",
		"navyrevolver", "gadgetpistol", "pistolxm3")
	add("AMMO_SMG", "microsmg", "smg", "smg_mk2", "assaultsmg", "combatpdw", "machinepistol", "minismg", "tecpistol")
	add("AMMO_RIFLE", "assaultrifle", "assaultrifle_mk2", "carbinerifle", "carbinerifle_mk2", "advancedrifle",
		"specialcarbine", "specialcarbine_mk2", "bullpuprifle", "bullpuprifle_mk2", "compactrifle", "militaryrifle",
		"heavyrifle", "tacticalrifle", "battlerifle")
	add("AMMO_MG", "mg", "combatmg", "combatmg_mk2", "gusenberg")
	add("AMMO_SHOTGUN", "pumpshotgun", "pumpshotgun_mk2", "sawnoffshotgun", "assaultshotgun", "bullpupshotgun",
		"heavyshotgun", "dbshotgun", "autoshotgun", "combatshotgun", "musket")
	add("AMMO_SNIPER", "sniperrifle", "heavysniper", "heavysniper_mk2", "marksmanrifle", "marksmanrifle_mk2", "precisionrifle")
	add("AMMO_RPG", "rpg")
	add("AMMO_GRENADELAUNCHER", "grenadelauncher", "compactlauncher")
	add("AMMO_GRENADELAUNCHER_SMOKE", "grenadelauncher_smoke")
	add("AMMO_MINIGUN", "minigun")
	add("AMMO_FIREWORK", "firework")
	add("AMMO_RAILGUN", "railgun", "railgunxm3")
	add("AMMO_HOMINGLAUNCHER", "hominglauncher")
	add("AMMO_EMPLAUNCHER", "emplauncher")
	add("AMMO_RAYPISTOL", "raypistol")
	add("AMMO_STUNGUN", "stungun", "stungun_mp")
	add("AMMO_FLAREGUN", "flaregun")
	add("AMMO_GRENADE", "grenade")
	add("AMMO_STICKYBOMB", "stickybomb")
	add("AMMO_PROXMINE", "proxmine")
	add("AMMO_BZGAS", "bzgas")
	add("AMMO_SMOKEGRENADE", "smokegrenade")
	add("AMMO_MOLOTOV", "molotov")
	add("AMMO_PIPEBOMB", "pipebomb")
	add("AMMO_SNOWBALL", "snowball")
	add("AMMO_BALL", "ball")
	add("AMMO_FLARE", "flare")
	add("AMMO_PETROLCAN", "petrolcan", "hazardcan", "fertilizercan")
	add("AMMO_FIREEXTINGUISHER", "fireextinguisher")
}

// ox_inventory ammo item -> GTA ammo type
var oxAmmo = map[string]string{
	"ammo-9":           "AMMO_PISTOL",
	"ammo-22":          "AMMO_PISTOL",
	"ammo-38":          "AMMO_PISTOL",
	"ammo-44":          "AMMO_PISTOL",
	"ammo-45":          "AMMO_PISTOL",
	"ammo-50":          "AMMO_PISTOL",
	"ammo-rifle":       "AMMO_RIFLE",
	"ammo-rifle2":      "AMMO_RIFLE",
	"ammo-shotgun":     "AMMO_SHOTGUN",
	"ammo-musket":      "AMMO_SHOTGUN",
	"ammo-sniper":      "AMMO_SNIPER",
	"ammo-heavysniper": "AMMO_SNIPER",
	"ammo-rocket":      "AMMO_RPG",
	"ammo-grenade":     "AMMO_GRENADELAUNCHER",
	"ammo-firework":    "AMMO_FIREWORK",
	"ammo-flare":       "AMMO_FLAREGUN",
	"ammo-emp":         "AMMO_EMPLAUNCHER",
	"ammo-laser":       "AMMO_RAYPISTOL",
	"ammo-railgun":     "AMMO_RAILGUN",
}

// qb-core style ammo items
var qbAmmo = map[string]string{
	"pistol_ammo":  "AMMO_PISTOL",
	"smg_ammo":     "AMMO_SMG",
	"rifle_ammo":   "AMMO_RIFLE",
	"mg_ammo":      "AMMO_MG",
	"shotgun_ammo": "AMMO_SHOTGUN",
	"snp_ammo":     "AMMO_SNIPER",
	"sniper_ammo":  "AMMO_SNIPER",
	"emp_ammo":     "AMMO_EMPLAUNCHER",
}

func weaponAmmoType(name, ammotype, ammoname string) string {
	if a := strings.ToUpper(strings.TrimSpace(ammotype)); strings.HasPrefix(a, "AMMO_") {
		return a
	}
	if a, ok := weaponAmmo[strings.ToLower(name)]; ok {
		return a
	}
	if a, ok := oxAmmo[strings.ToLower(ammoname)]; ok {
		return a
	}
	if a, ok := qbAmmo[strings.ToLower(ammoname)]; ok {
		return a
	}
	if a := strings.ToUpper(ammoname); strings.HasPrefix(a, "AMMO_") {
		return a
	}
	if a := strings.ToLower(ammoname); strings.HasPrefix(a, "weapon_") {
		// thrown weapons in ox use themselves as ammo (e.g. WEAPON_SNOWBALL)
		if t, ok := weaponAmmo[a]; ok {
			return t
		}
	}
	return ""
}

func ammoItemType(name, ammotype string) string {
	if a := strings.ToUpper(strings.TrimSpace(ammotype)); strings.HasPrefix(a, "AMMO_") {
		return a
	}
	n := strings.ToLower(name)
	if a, ok := oxAmmo[n]; ok {
		return a
	}
	if a, ok := qbAmmo[n]; ok {
		return a
	}
	return ""
}
