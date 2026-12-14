"""Sample library and in-memory player for the offline TV demo."""

import threading
import time

ALBUMS, ARTISTS, TRACKS = [], [], []
GENRES = []
for number, (artist, title, genre) in enumerate([
    ('Mira Vale', 'First Light', 'Ambient'),
    ('Northbank', 'Signals in the Snow', 'Electronic'),
    ('June Harbour', 'Evening Tides', 'Indie'),
    ('Glass Hours', 'The Quiet Between', 'Classical'),
    ('Aster Relay', 'Open Circuit', 'Electronic'),
    ('Wild Fern', 'Understory', 'Ambient'),
], 1):
    aid, rid = f'album-{number}', f'artist-{number}'
    ALBUMS.append(dict(id=aid, name=title, artist=artist, artistId=rid,
                       year=2025, genres=[genre], tracks=4, duration=844, cover=f'{aid}-1'))
    ARTISTS.append(dict(id=rid, name=artist, albums=1, tracks=4))
    tracks = [
        ('Northern Air', 'Soft Focus', 'Blue Hour'),
        ('Night Radio', 'White Lines', 'Drift Signal'),
        ('Silver Beach', 'Slow Current', 'Stay Awhile'),
        ('The Window', 'Study in Blue', 'Quiet Steps'),
        ('Antenna', 'Low Voltage', 'After the Pulse'),
        ('Loam', 'Moss Garden', 'Through the Canopy'),
    ]
    for index, name in enumerate((title, *tracks[number-1]), 1):
        TRACKS.append(dict(id=f'{aid}-{index}', title=name, artist=artist, albumArtist=artist,
                           album=title, albumId=aid, artistId=rid, genres=[genre], year=2025,
                           number=index, duration=185+index*10, cover=True,
                           added='2026-12-01T10:00:00Z'))
for name in dict.fromkeys(genre for album in ALBUMS for genre in album['genres']):
    albums = [album for album in ALBUMS if name in album['genres']]
    GENRES.append(dict(id=name.lower(), name=name, albums=len(albums), tracks=len(albums)*4))
PLAYLISTS = [
    dict(id='night', name='After dark', tracks=TRACKS[::4], count=len(TRACKS[::4])),
    dict(id='morning', name='Slow mornings', tracks=TRACKS[1::4], count=len(TRACKS[1::4])),
]


def library(parts, query):
    if not parts:
        return None
    kind = parts[0]
    collections = dict(albums=ALBUMS, artists=ARTISTS, genres=GENRES, tracks=TRACKS, playlists=PLAYLISTS)
    if kind == 'search':
        term = query.get('q', [''])[0].casefold()
        return {key: [entry for entry in collections[key]
                      if term and term in str(entry.get('name', entry.get('title', ''))).casefold()]
                for key in ('tracks', 'albums', 'artists')}
    collection = collections.get(kind)
    if collection is None:
        return None
    if len(parts) == 1:
        return collection
    value = next((entry for entry in collection
                  if parts[1] == (entry['name'] if kind == 'playlists' else entry['id'])), None)
    if value is None:
        return None
    if kind == 'albums':
        return {**value, 'trackList': [track for track in TRACKS if track['albumId'] == value['id']]}
    if kind in ('artists', 'genres'):
        artist = kind == 'artists'
        albums = [album for album in ALBUMS
                  if (album['artistId'] == value['id'] if artist else value['name'] in album['genres'])]
        if len(parts) > 2 and parts[2] == 'tracks':
            album_ids = {album['id'] for album in albums}
            return [track for track in TRACKS if track['albumId'] in album_ids]
        return {**value, 'albumList': albums}
    return value


class Player:
    def __init__(self):
        self.lock = threading.Lock()
        self.queue = TRACKS[::4].copy()
        self.index = 0
        self.mode = 'paused'
        self.position = 46
        self.since = time.monotonic()
        self.shuffle = False
        self.repeat = 'off'
        self.volume = 70

    def current_position(self):
        elapsed = time.monotonic() - self.since if self.mode == 'playing' else 0
        duration = self.queue[self.index]['duration'] if self.queue else 0
        return min(duration, self.position + elapsed)

    def state(self):
        with self.lock:
            return dict(state=self.mode, queue=list(self.queue), index=self.index,
                        track=self.queue[self.index] if self.queue else None,
                        position=self.current_position(), shuffle=self.shuffle,
                        repeat=self.repeat, volume=self.volume)

    def change(self, action, body):
        with self.lock:
            self.position, self.since = self.current_position(), time.monotonic()
            if action in ('play', 'queue/add'):
                ids = {track['id']: track for track in TRACKS}
                tracks = [ids[id] for id in body.get('tracks', []) if id in ids]
                if action == 'play' and tracks:
                    self.queue, self.mode, self.position = tracks, 'playing', 0
                    self.index = min(len(tracks)-1, max(0, body.get('index', 0)))
                    self.shuffle = bool(body.get('shuffle'))
                elif action == 'queue/add':
                    if not self.queue and tracks:
                        self.index = 0
                    if body.get('next'):
                        at = self.index + 1 if self.queue else 0
                        self.queue[at:at] = tracks
                    else:
                        self.queue.extend(tracks)
            elif action == 'queue/clear':
                self.queue, self.mode, self.index, self.position = [], 'stopped', -1, 0
            elif action == 'queue/remove' and self.queue:
                index = max(0, min(body.get('index', 0), len(self.queue)-1))
                self.queue.pop(index)
                self.index = max(0, min(self.index - (index < self.index), len(self.queue)-1))
                if not self.queue:
                    self.mode, self.index = 'stopped', -1
            elif action == 'queue/move' and self.queue:
                source, target = body.get('from', -1), body.get('to', -1)
                if 0 <= source < len(self.queue) and 0 <= target < len(self.queue):
                    current = self.queue[self.index]
                    self.queue.insert(target, self.queue.pop(source))
                    self.index = self.queue.index(current)
            elif action in ('next', 'previous', 'jump') and self.queue:
                step = 1 if action == 'next' else -1
                self.index = max(0, min(len(self.queue)-1, body.get('index', self.index+step)))
                self.position = 0
                if action == 'jump':
                    self.mode = 'playing'
            elif action == 'pause' or (action == 'toggle' and self.mode == 'playing'):
                self.mode = 'paused' if self.queue else 'stopped'
            elif action in ('resume', 'toggle') and self.queue:
                self.mode = 'playing'
            elif action == 'stop':
                self.mode, self.position = 'stopped', 0
            elif action == 'seek':
                self.position = max(0, body.get('position', 0))
            elif action == 'shuffle':
                self.shuffle = bool(body.get('on'))
            elif action == 'repeat':
                self.repeat = body.get('mode', 'off')
            elif action == 'volume':
                self.volume = body.get('volume', 70)
            else:
                return False
            return True
