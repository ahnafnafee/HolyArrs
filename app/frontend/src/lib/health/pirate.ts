// What the pirate says in /why/pirate.mp3, with the second each word starts.
export const PIRATE: readonly (readonly [number, string])[] = [
	[0, 'Avast,'], [0.7, 'ye'], [1.1, 'landlubber!'],
	[2.7, 'Ye'], [2.94, 'be'], [3.16, "sayin'"], [3.68, 'it'], [3.8, 'wrong.'],
	[5.14, 'Say'], [5.42, 'it'], [5.58, 'like'], [5.78, 'a'], [5.92, 'pirate:'], [7.16, 'Arr!'],
	[8.48, 'Now'], [8.8, 'more'], [9.26, 'than'], [9.48, 'one:'], [10.68, 'Arrs!'],
	[12.04, 'HolyArrs!'], [14.3, 'Now'], [14.6, 'go'], [15.0, 'tell'], [15.64, 'your'], [16.0, 'crew.'],
];
const NAME = PIRATE.findIndex(([, word]) => word.startsWith('Holy'));

/** How many words he has said at this second. */
export const wordsAt = (seconds: number) => PIRATE.filter(([at]) => at <= seconds).length;
/** Whether the name of the app is the word he just started. */
export const saysName = (before: number, now: number) => before <= NAME && now > NAME;
