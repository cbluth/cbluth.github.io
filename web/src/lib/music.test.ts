import { describe as group, expect, it } from 'vitest';
import { clock, describe, shuffled, siteTrack, step } from './music';

group('describe', () => {
  it('reads names', () => {
    expect(describe('01 - Artist - Song_Name.mp3')).toEqual({ title: 'Song Name', artist: 'Artist', album: undefined });
    expect(describe('Track.flac', 'Best Of/')).toEqual({ title: 'Track', artist: undefined, album: 'Best Of' });
    expect(describe('2024.mp3').title).toBe('2024');
  });
  it('makes site tracks: tags first, else from the name', () => {
    const url = '/music/0123/master.m3u8';
    expect(siteTrack({ id: '0123', name: 'My Album/02 A - Song.mp3', url })).toEqual({
      id: '0123',
      url,
      title: 'Song',
      artist: 'A',
      album: 'My Album',
      cover: undefined,
      credit: undefined,
      source: '/private/music/My Album/02 A - Song.mp3',
    });
    expect(siteTrack({ id: '0123', name: 'x/02 A - Song.mp3', title: 'Real', url, cover: '/c.jpg' })).toEqual({
      id: '0123',
      url,
      title: 'Real',
      artist: undefined,
      album: 'x',
      cover: '/c.jpg',
      credit: undefined,
      source: '/private/music/x/02 A - Song.mp3',
    });
  });
});

group('clock', () => {
  it('formats', () => {
    expect(clock(0)).toBe('0:00');
    expect(clock(65.9)).toBe('1:05');
    expect(clock(3725)).toBe('1:02:05');
    expect(clock(NaN)).toBe('–:––');
  });
});

group('order', () => {
  it('shuffles all, first first', () => {
    const o = shuffled(5, 3);
    expect(o[0]).toBe(3);
    expect([...o].sort()).toEqual([0, 1, 2, 3, 4]);
  });
  it('steps with repeat', () => {
    const o = [2, 0, 1];
    expect(step(o, 2, 1, 'off')).toBe(0);
    expect(step(o, 1, 1, 'off')).toBe(-1);
    expect(step(o, 1, 1, 'all')).toBe(2);
    expect(step(o, 2, -1, 'all')).toBe(1);
    expect(step(o, 2, -1, 'off')).toBe(-1);
    expect(step(o, 9, 1, 'off')).toBe(2);
    expect(step([], 0, 1, 'all')).toBe(-1);
  });
});
