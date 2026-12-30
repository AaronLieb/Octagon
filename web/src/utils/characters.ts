import { Character, CharactersResponse } from '../types';
import { api } from './api';

let cached: Promise<Character[]> | null = null;

/** Load the character list, once per page load. A failure is retried next time. */
export function loadCharacters(): Promise<Character[]> {
  if (!cached) {
    cached = api<CharactersResponse>('/api/characters').then(data => data.characters || []);
    cached.catch(() => { cached = null; });
  }
  return cached;
}
