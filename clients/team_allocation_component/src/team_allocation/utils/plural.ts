/** "1 student", "2 students". Only for words whose plural adds an s. */
export const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
