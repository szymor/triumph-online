package sim

// Sound names a file in assets/sounds, without the extension.
type Sound string

const (
	soundGun            Sound = "m-162"
	soundTankGun        Sound = "gun2"
	soundPlasma         Sound = "plasma-3"
	soundFlame          Sound = "flame-2"
	soundThrow          Sound = "grenade"
	soundExplosion      Sound = "exp"
	soundBigExplosion   Sound = "bigexp"
	soundBounce         Sound = "metalbounce"
	soundTankHit        Sound = "plasma"
	soundPickWeapon     Sound = "joint"
	soundPickGrenade    Sound = "joint1"
	soundCrush          Sound = "plantcrush"
	soundCommanderDies  Sound = "aaah"
	soundTroopDies      Sound = "hna"
	soundKrateBorn      Sound = "a-born"
	soundKrateBites     Sound = "a-attack"
	soundKrateSpits     Sound = "a-spit"
	soundKrateDies      Sound = "a-dead"
	soundHatch          Sound = "e-birth"
	soundEggDies        Sound = "e-death"
	soundMutate         Sound = "ba-mutate"
	soundAdvancedSpawns Sound = "ba-sound"
	soundAdvancedDies   Sound = "ba-death"
	soundTruckComes     Sound = "truckcome"
	soundTruckGoes      Sound = "truckgo"
	soundFlyby          Sound = "flyby"
	soundGroundReinf    Sound = "reinforcements"
	soundAerialReinf    Sound = "airstrikeapprooved"
	soundGroundSupport  Sound = "groundsupport"
	soundBlitz          Sound = "blitzkrieg"
	soundCommanderReady Sound = "defend-2"
	soundDoorOpens      Sound = "joint3"
	soundDoorCloses     Sound = "joint4"
	soundTerminal       Sound = "bleep"
	soundUnlock         Sound = "menu3"
	soundMetal          Sound = "metaldoor"
	soundShatter        Sound = "shatter"
	soundAlarm          Sound = "allarm"
	soundCannon         Sound = "plasma3"
	soundBot            Sound = "sniper"
	soundSuit           Sound = "servo2"
	soundSuitGun        Sound = "smac"
	soundJump           Sound = "a-hurt"
	soundTeleport       Sound = "teleport-2"
	soundZipline        Sound = "zipline-2"
	soundLanding        Sound = "p-wiff"
	soundZiplineComes   Sound = "infiltration"
	soundCrystal        Sound = "ching-echo"
	soundEnergy         Sound = "energy"
	soundBeam           Sound = "lowdrone"
	soundOrderNormal    Sound = "caution"
	soundOrderAttack    Sound = "attack"
	soundOrderFollow    Sound = "follow"
	soundOrderDefend    Sound = "defend"
)

// AllSounds gives every sound a number for the network protocol.
var AllSounds = [...]Sound{
	soundGun, soundTankGun, soundPlasma, soundFlame, soundThrow, soundExplosion, soundBigExplosion, soundBounce,
	soundTankHit, soundPickWeapon, soundPickGrenade, soundCrush, soundCommanderDies, soundTroopDies, soundKrateBorn,
	soundKrateBites, soundKrateSpits, soundKrateDies, soundHatch, soundEggDies, soundMutate, soundAdvancedSpawns,
	soundAdvancedDies, soundTruckComes, soundTruckGoes, soundFlyby, soundGroundReinf, soundAerialReinf,
	soundGroundSupport, soundBlitz, soundCommanderReady, soundDoorOpens, soundDoorCloses, soundTerminal,
	soundUnlock, soundMetal, soundShatter, soundAlarm, soundCannon, soundBot, soundSuit, soundSuitGun, soundJump,
	soundTeleport, soundZipline, soundLanding, soundZiplineComes, soundCrystal, soundEnergy, soundBeam,
	soundOrderNormal, soundOrderAttack, soundOrderFollow, soundOrderDefend,
}

// say plays a sound. The same sound is heard only once per tick.
func (w *World) say(s Sound) {
	for _, other := range w.sounds {
		if other == s {
			return
		}
	}
	w.sounds = append(w.sounds, s)
}
