// Browsers slow down the timers of a hidden page, but not those of a worker. This one wakes the game up.
'use strict';
let timer = 0;
onmessage = e => {
	clearInterval(timer);
	if (e.data) timer = setInterval(() => postMessage(0), 50);
};
