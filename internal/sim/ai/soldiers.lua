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
	if every(100) then
		for i = 1, #all do
			local t = all[i]
			local whim, order = t.whim, t.order
			if order == "follow" then
				if t.leader then
					t:turn_to(t.leader)
				end
			elseif whim == 11 or whim == 12 then
				t:aim("Egg")
			elseif order == "attack" or whim <= 5 then
				t:aim("Krate")
			elseif whim > 12 then
				t:march()
			end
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

	local aiming, shooting = every(100), every(200)
	for i = 1, #all do
		local v = all[i]
		local mood, whim = v.mood, v.whim
		if mood < 5 then
			v:start()
		elseif mood >= 25 then
			v:stop()
		end
		if aiming then
			if whim <= 10 then
				v:aim("Krate")
			elseif whim <= 12 then
				v:aim("Egg")
			else
				v:march()
			end
		end
		if shooting and mood > 10 and mood <= 15 then
			v:shoot("Bullet")
			say(gun)
		end
	end
end

function cannons(all)
	local rolling, aiming, shooting = every(2000), every(100), every(150)
	for i = 1, #all do
		local c = all[i]
		if rolling then
			roll(c)
		end
		if c.manned then
			local mood = c.mood
			if aiming and c.whim <= 10 then
				c:aim("Krate")
			end
			if shooting and mood > 5 and mood <= 10 then
				c:shoot("PlasmaFlash")
				c:shoot("PlasmaBall")
				say("plasma3")
			end
		end
	end
end
