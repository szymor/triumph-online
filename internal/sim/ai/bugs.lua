-- Krates, Advanced Krates, eggs, and Krates that jump.
--
-- The moods of a bug:
--   0 to 5    walk
--   6 to 9    hunt commander 1 to 4
--   10        hunt vehicles
--   11        hunt troops
--   12        just bit a troop
--   13        look for an evolver plant (only Krates)
--   15 to 19  stand still. An Advanced Krate gives birth to Krates, and in some missions a Krate jumps

local hunting_soldiers = { [10] = true, [11] = true, [12] = true, [13] = true }

-- hunt decides where bugs go. Both kinds share it, but each has its own timers.
local function hunt(all, kind)
	local new_mood, new_whim = every(2000), every(100)
	local notices, chases = kind .. " notices", kind .. " chases"
	for i = 1, #all do
		local bug = all[i]
		if new_mood then
			bug.mood = random(20)
		end
		if new_whim then
			bug.whim = random(30)
		end
		local mood = bug.mood
		if mood <= 5 then
			bug:start()
		elseif mood >= 15 then
			bug:stop()
		end

		-- A commander who comes close gets all the attention.
		for n = 1, PLAYERS do
			local c = commander(n)
			if c and bug:near(c) and during(notices, 330, n) then
				mood = commander_mood(n)
				bug.mood = mood
			end
		end
		if mood >= 6 and mood <= 9 and during(chases, 100, mood) then
			local c = commander(mood - 5)
			if c then
				bug:turn_to(c)
			end
		end
		if mood == 11 and not newest("Troop") then
			mood = random(20)
			bug.mood = mood
		end

		local prey
		if mood == 10 and during(chases, 100, mood) then
			prey = newest("Tank") or newest("GroundBot")
		elseif mood == 11 and during(chases, 50, mood) then
			prey = newest("Troop")
		elseif mood == 13 and kind == "Krate" and during(chases, 50, mood) then
			prey = newest("Growplant")
		end
		if prey then
			bug:turn_to(prey)
		end
	end
end

local function spit(rule, who)
	if once(rule, #who > 0) then
		say("a-spit")
		for i = 1, #who do
			local bug = who[i]
			bug:shoot("Spit")
		end
	end
end

local function start_biting(who, mood)
	if #who == 0 then
		return
	end
	say("a-attack")
	for i = 1, #who do
		local bug = who[i]
		bug.mood = mood
		bug:bite()
	end
end

-- bold picks the bugs that dare to bite now.
local function bold(bugs, boldness)
	local out = {}
	for i = 1, #bugs do
		if bugs[i].whim <= boldness then
			out[#out + 1] = bugs[i]
		end
	end
	return out
end

-- bite attacks soldiers that a bug has just touched, and troops again and again.
local function bite(all, rule, boldness)
	for n = 1, PLAYERS do
		local c = commander(n)
		if c then
			local who = bold(just_touched(all, c), boldness)
			if once(rule .. " commander " .. n, #who > 0) then
				start_biting(who, commander_mood(n))
			end
		end
	end

	local first, touching = touched_troops(all)
	first = bold(first, 10)
	touching = bold(touching, 10)
	if #touching > 0 and not during(rule .. " again", 3000) then
		touching = {}
	end
	if once(rule .. " troop", #first > 0) then
		start_biting(first, 12)
	end
	start_biting(touching, 12)
end

-- Krates.

-- A Krate thinks even while it is dying.
function krates_think(all)
	hunt(all, "Krate")
end

function krates_attack(all)
	local at_troops, at_commander = {}, {}
	for n = 1, PLAYERS do
		at_commander[n] = {}
	end
	for i = 1, #all do
		local bug = all[i]
		if bug.whim <= 2 then
			local mood = bug.mood
			local who = hunting_soldiers[mood] and at_troops or at_commander[mood - 5]
			if who then
				who[#who + 1] = bug
			end
		end
	end
	spit("Krate spits at troops", at_troops)
	for n = 1, PLAYERS do
		spit("Krate spits at commander " .. n, at_commander[n])
	end
	bite(all, "Krate bites", 20)
end

-- krates_jump lets waiting Krates take off. Most missions have no jumping bugs.
function krates_jump(all)
	local ready = {}
	for i = 1, #all do
		local bug = all[i]
		if bug.mood == 15 then
			ready[#ready + 1] = bug
		end
	end
	if once("Krate jumps", #ready > 0 and count("Shadow") < JUMPERS) then
		say("a-hurt")
		for i = 1, #ready do
			local bug = ready[i]
			bug:jump()
		end
	end
end

-- shadows moves the shadows of Krates in the air. They land when they touch a soldier.
function shadows(all)
	local new_mood, new_whim = every(2000), every(100)
	for i = 1, #all do
		local s = all[i]
		if new_mood then
			s.mood = random(20)
		end
		if new_whim then
			s.whim = random(30)
		end
		local mood = s.mood
		if mood <= 5 then
			s:start()
		elseif mood >= 15 then
			s:stop()
		elseif mood <= 9 then
			local c = during("Shadow chases", 100, mood) and commander(mood - 5)
			if c then
				s:turn_to(c)
			end
		elseif mood == 11 then
			local prey = newest("Troop")
			if not prey then
				s.mood = random(20)
			elseif during("Shadow chases", 50, mood) then
				s:turn_to(prey)
			end
		end
		if s.outside then
			s:turn_to(512, 270)
			s:start()
		end
	end
end

-- Advanced Krates.

function advanced_think(all)
	hunt(all, "Advanced")
end

function advanced_attack(all)
	local at_troops, at_commander = {}, {}
	for i = 1, #all do
		local bug = all[i]
		if bug.whim <= 2 then
			local mood = bug.mood
			-- They do not spit at what they can bite.
			if hunting_soldiers[mood] then
				if not bug:touches("Commander") and not bug:touches("Troop") then
					at_troops[#at_troops + 1] = bug
				end
			elseif mood >= 6 and mood < 6 + PLAYERS and count("Commander") > 0 and not bug:touches("Commander") then
				at_commander[#at_commander + 1] = bug
			end
		end
	end
	spit("Advanced spits at troops", at_troops)
	spit("Advanced spits at commanders", at_commander)
	bite(all, "Advanced bites", 15)
end

function advanced_breed(all)
	local mothers = {}
	for i = 1, #all do
		local bug = all[i]
		if bug.mood >= 15 and not bug.biting and not bug.outside then
			mothers[#mothers + 1] = bug
		end
	end
	if once("Advanced breeds", #mothers > 0 and count("Krate") < CAP) then
		say("ba-sound")
		for i = 1, #mothers do
			local bug = mothers[i]
			bug:spawn("Krate")
			bug:spawn("Splat")
		end
	end
end

-- Eggs.

function eggs(all)
	if every(500) then
		for i = 1, #all do
			local egg = all[i]
			egg.mood = random(100)
		end
	end
	local ready = {}
	for i = 1, #all do
		local egg = all[i]
		if egg.mood <= 3 then
			ready[#ready + 1] = egg
		end
	end
	-- Nothing hatches in the first half second, before all moods are rolled.
	if once("egg hatches", #ready > 0 and seconds() > 0.5 and count("Krate") < CAP) then
		say("e-birth")
		for i = 1, #ready do
			local egg = ready[i]
			egg:hatch()
		end
	end
end
