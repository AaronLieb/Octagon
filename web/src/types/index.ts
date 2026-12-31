export * from './api.gen';

// Set states used by start.gg.
export const COMPLETED = 3;
export const IN_PROGRESS = 2;
export const CALLED = 6;
export const READY_STATES = [1, 4, 7]; // not started, ready, queued
export const STARTED_STATES = [IN_PROGRESS, 6]; // in progress, called
