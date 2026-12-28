-- Troops, the tanks and ground bots that fight for them, and the gunners in cannons.

local function roll(unit)
	unit.mood = random(30)
	unit.whim = random(15)
end

function troops(all)
	if every(2000) then
		for i = 1, #all do
			local t = all[i]
			roll(t)
		end
	end

	-- Walk or stand still.
	for i = 1, #all do
		local t = all[i]
		local mood, order = t.mood, t.order
		if order == "follow" then
			local leader = t.leader
			if leader and t:overlaps(leader) then
				t:stop()
			else
				t:start()
			end
		elseif mood >= 0 and (mood < 5 and order ~= "defend" or mood < 10 and order == "attack") then
			t:start()
		elseif mood >= 25 then
			t:stop()
		end
	end

	-- Turn to a leader, a bug, an egg, or where the mission leads.
	for i = 1, #all do
		local t = all[i]
		local whim, order = t.whim, t.order
		if order == "follow" then
			if during("Troop follows", 100) and t.leader then
				t:turn_to(t.leader)
			end
		elseif whim == 11 or whim == 12 then
			if during("Troop aims at eggs", 100) then
				t:aim("Egg")
			end
		elseif order == "attack" then
			-- Two rules of the original, so two timers.
			if during("Troop attacks", 100, whim > 12 and 1 or 0) then
				t:aim("Krate")
			end
		elseif whim <= 5 then
			if during("Troop aims at Krates", 100) then
				t:aim("Krate")
			end
		elseif whim > 12 and during("Troop marches", 100) then
			t:march()
		end
	end

	each_order("Troop", function(t, order, player)
		t.order = order
		if order == "attack" then
			t:start()
			t.mood = t.mood - 7
		elseif order == "follow" then
			t.player = player
		elseif order == "defend" then
			t:stop()
		end
	end)

	-- Fire. The numbers are milliseconds between shots of the auto gun, the plasma gun and the flame gun.
	for i = 1, #all do
		local t = all[i]
		local mood = t.mood
		if mood > 5 and mood <= 10 then
			if t.order == "defend" then
				t:fire(200, 250, 200)
			else
				t:fire(400, 350, 250)
			end
		end
	end
end

-- vehicles controls all tanks, or all ground bots.
function vehicles(all, kind, gun)
	if every(2000) then
		for i = 1, #all do
			local v = all[i]
			roll(v)
		end
	end
	each_order(kind, function(v, order)
		if order == "attack" then
			v:start()
			v.whim = 12
		elseif order == "defend" then
			v:stop()
			v.whim = 7
		end
	end)

	local aims, shoots = kind .. " aims", kind .. " shoots"
	for i = 1, #all do
		local v = all[i]
		local mood, whim = v.mood, v.whim
		if mood < 5 then
			v:start()
		elseif mood >= 25 then
			v:stop()
		end
		if whim <= 10 then
			if during(aims, 100, 1) then
				v:aim("Krate")
			end
		elseif whim <= 12 then
			if during(aims, 100, 2) then
				v:aim("Egg")
			end
		elseif during(aims, 100, 3) then
			v:march()
		end
		if mood > 10 and mood <= 15 and during(shoots, 200) then
			v:shoot("Bullet")
			say(gun)
		end
	end
end

function cannons(all)
	local rolling = every(2000)
	for i = 1, #all do
		local c = all[i]
		if rolling then
			roll(c)
		end
		-- An empty cannon keeps this timer going too.
		local aiming = c.whim <= 10 and during("Cannon aims", 100)
		if c.manned then
			local mood = c.mood
			if aiming then
				c:aim("Krate")
			end
			if mood > 5 and mood <= 10 and during("Cannon shoots", 150) then
				c:shoot("PlasmaFlash")
				c:shoot("PlasmaBall")
				say("plasma3")
			end
		end
	end
end
