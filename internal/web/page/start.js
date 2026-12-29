// Loads the game, shows how far it is, and says what is wrong if it cannot run. Then it makes the browser and the game
// get along. The game's side of this is internal/client/platform_js.go.
'use strict';

const find = id => document.getElementById(id);
const downloads = 'You can also download the game for Windows or Linux: github.com/szymor/triumph-online/releases';

// What the game tells this page.
const triumph = window.triumph = {
	busy: false, // a battle or an online room would be lost
	started() { // the first picture is ready
		find('cover').hidden = true;
		focusGame();
	},
	unpacked: 0, // sounds
	// unpack turns a sound file into what the game plays: two channels of 16 bits.
	async unpack(file, rate) {
		const audio = await new OfflineAudioContext(2, 1, rate).decodeAudioData(file.buffer);
		const left = audio.getChannelData(0), right = audio.getChannelData(audio.numberOfChannels > 1 ? 1 : 0);
		const out = new DataView(new ArrayBuffer(4 * audio.length));
		const whole = v => Math.max(-32768, Math.min(32767, Math.round(v * 32768)));
		for (let i = 0; i < audio.length; i++) {
			out.setInt16(4 * i, whole(left[i]), true);
			out.setInt16(4 * i + 2, whole(right[i]), true);
		}
		triumph.unpacked++;
		return new Uint8Array(out.buffer);
	},
};

function fail(what, why, details, button = 'Try again') {
	triumph.busy = false;
	find('what').textContent = what;
	find('why').textContent = why;
	find('details').textContent = details || '';
	find('details').hidden = !details;
	find('again').textContent = button;
	find('loading').hidden = true;
	find('trouble').hidden = false;
	find('cover').hidden = false;
	find('again').focus();
}
find('again').onclick = () => location.reload();

// Loading.

function missing() {
	if (typeof WebAssembly !== 'object' || !WebAssembly.instantiateStreaming || !window.ReadableStream) {
		return 'This browser is too old for the game. Please update it, or try another one.';
	}
	if (!document.createElement('canvas').getContext('webgl2')) {
		return 'The game needs WebGL 2 to draw. Turn on hardware acceleration in the settings of your browser, or try another one.';
	}
	return '';
}

function script(src) {
	return new Promise((loaded, failed) => {
		const s = document.createElement('script');
		s.src = src;
		s.onload = loaded;
		s.onerror = () => failed(new Lost());
		document.head.append(s);
	});
}

class Lost extends Error {} // the connection
class Refused extends Error {} // the server has answered with an error

function progress(part) {
	const percent = Math.min(100, Math.floor(part * 100));
	find('done').style.width = percent + '%';
	find('bar').setAttribute('aria-valuenow', percent);
	find('state').textContent = percent < 100 ? `Loading… ${percent}%` : 'Starting…';
}

// load fetches the game. The browser already compiles what has arrived.
async function load(imports) {
	let answer;
	try {
		answer = await fetch('triumph.wasm');
	} catch {
		throw new Lost();
	}
	if (!answer.ok) throw new Refused(answer.status);
	const size = Number(answer.headers.get('Triumph-Size'));
	const reader = answer.body.getReader();
	let got = 0, broken = false;
	const stream = new ReadableStream({
		async pull(c) {
			try {
				const {done, value} = await reader.read();
				if (done) return c.close();
				got += value.length;
				if (size) progress(got / size);
				c.enqueue(value);
			} catch (e) {
				broken = true;
				c.error(e);
			}
		},
	});
	try {
		const headers = {'Content-Type': 'application/wasm'};
		return (await WebAssembly.instantiateStreaming(new Response(stream, {headers}), imports)).instance;
	} catch (e) {
		throw broken || size && got < size ? new Lost() : e;
	}
}

async function start() {
	const lack = missing();
	if (lack) return fail('The game cannot run here', `${lack} ${downloads}`);
	let output = '', code = 0;
	try {
		await script('wasm_exec.js');
		const write = fs.writeSync, decoder = new TextDecoder();
		fs.writeSync = (to, bytes) => {
			output = (output + decoder.decode(bytes)).slice(-2000);
			return write(to, bytes);
		};
		const go = new Go();
		if (!window.AudioContext && !window.webkitAudioContext) go.argv.push('-no-sound');
		go.exit = c => { code = c; };
		const instance = await load(go.importObject);
		progress(1);
		await new Promise(shown => setTimeout(shown, 50)); // so that the last step is on the screen
		await go.run(instance);
	} catch (e) {
		console.error(e);
		if (e instanceof Lost) {
			return fail('The download was interrupted', 'The server does not answer, or the connection broke. Check your connection and try again.');
		}
		if (e instanceof Refused) {
			return fail('The server could not send the game', 'Try again in a while.', `Error ${e.message}`);
		}
		return fail('The game could not start', `Your browser may have too little memory left. ${downloads}`, String(e));
	}
	fail('The game has stopped', 'Something went wrong. Your campaign is saved before every mission.', output.trim() || `Code ${code}`, 'Start again');
}

// Keys. The game takes them all, except for the shortcuts of the browser. During a battle it gets those too.

const focusGame = () => {
	if (find('cover').hidden) document.querySelector('canvas')?.focus();
};
window.addEventListener('focus', focusGame);

window.addEventListener('keydown', e => {
	focusGame();
	const typed = e.altKey || e.getModifierState('AltGraph'); // such as ą
	const shortcut = e.key === 'F5' || e.key === 'F12' ||
		(e.ctrlKey || e.metaKey) && !typed && !['Control', 'Meta', 'Shift'].includes(e.key);
	if (shortcut && !triumph.busy) e.stopImmediatePropagation();
}, true);

window.addEventListener('beforeunload', e => {
	if (triumph.busy) e.preventDefault(); // Ctrl and W close a page, and they are easy to hit
});

// Hidden pages get no frames, but an online game goes on. A timer gives the frames then.

const nextFrame = window.requestAnimationFrame.bind(window);
let turn = 0, waiting = [], tick = null;

function schedule() {
	const mine = ++turn;
	tick = time => {
		if (mine !== turn) return; // it has already run in the other way
		turn++;
		const all = waiting;
		waiting = [];
		for (const f of all) f(time);
	};
	if (!document.hidden) nextFrame(tick);
}

window.requestAnimationFrame = f => {
	waiting.push(f);
	if (waiting.length === 1) schedule();
	return 0; // nothing here takes a request back
};

const timer = new Worker('timer.js');
timer.onmessage = () => {
	if (document.hidden && waiting.length) tick(performance.now());
};
document.addEventListener('visibilitychange', () => {
	timer.postMessage(document.hidden);
	if (waiting.length) schedule();
});

start();
