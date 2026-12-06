// Timing marks the interview room records for the end-to-end tests and for measuring the pause after you stop talking.
interface Window {
  __ivTimings?: { endOfSpeechToFirstSoundMs: number; sttWaitMs: number; firstSayMs?: number; doneMs?: number }[];
  __ivTrace?: string[];
}
