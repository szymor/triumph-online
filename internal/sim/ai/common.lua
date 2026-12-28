-- What the scripts in this folder share. README.md describes the functions and fields that the game adds.

-- The original's rules are timers and dice. Every unit has two dice:
--   mood  is rolled every 2 seconds and picks what a unit does
--   whim  is rolled more often and picks its target, or whether it attacks

local before = {}

-- once passes a condition on only at the moment it becomes true. The original has one such memory per
-- rule and not per unit: while one bug wants to spit, no other bug can start to. This limits how often
-- a crowd attacks.
function once(rule, now)
	local was = before[rule]
	before[rule] = now
	return now and not was
end

-- commander_mood returns the mood in which a bug hunts a commander: 6 to 9 for commander 1 to 4.
function commander_mood(n)
	return 5 + n
end
