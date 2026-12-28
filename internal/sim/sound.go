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
	soundOrderNormal    Sound = "caution"
	soundOrderAttack    Sound = "attack"
	soundOrderFollow    Sound = "follow"
	soundOrderDefend    Sound = "defend"
)

// say plays a sound. The same sound is heard only once per tick.
func (w *World) say(s Sound) {
	for _, other := range w.sounds {
		if other == s {
			return
		}
	}
	w.sounds = append(w.sounds, s)
}
