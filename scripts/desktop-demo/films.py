"""Sample responses for the Jellyfin routes read by the native TV app."""

TICKS = 10_000_000
LIBRARIES = [
    dict(Id='movies', Name='Movies', CollectionType='movies'),
    dict(Id='series', Name='Series', CollectionType='tvshows'),
    dict(Id='animation', Name='Animation', CollectionType='movies'),
]


def item(id, title, kind, minutes=0, **extra):
    return dict(Id=id, Name=title, Type=kind, ProductionYear=2025,
                Overview='Follow a journey through quiet landscapes, remote towns and unexpected encounters.',
                RunTimeTicks=minutes * 60 * TICKS, ImageTags={'Primary': id},
                BackdropImageTags=['forest'], **extra)


MOVIES = [item(id, title, 'Movie', length) for id, title, length in [
    ('winter', 'A Winter Trail', 92), ('north', 'The Northern Line', 108),
    ('lake', 'Where the Lake Ends', 101), ('garden', 'The Clockwork Garden', 94),
    ('paper', 'Paper Skies', 83), ('moons', 'Three Small Moons', 78),
]]
SHOWS = [item(id, title, 'Series') for id, title in [
    ('forest', 'Beyond the Forest'), ('coast', 'The Far Coast'),
    ('letters', 'Letters from Tomorrow'), ('signal', 'The Last Signal'),
]]
SEASONS = {
    show['Id']: [
        item(f"{show['Id']}-s{season}", f'Season {season}', 'Season',
             IndexNumber=season, SeriesId=show['Id'])
        for season in (1, 2)
    ]
    for show in SHOWS
}
EPISODE_TITLES = {
    'forest': [
        ['Into the Forest', 'A Place to Begin', 'The Crossing',
         'The Forest at Night', 'A New Companion', 'The Long Way Home'],
        ['New Paths', 'The First Snow', 'Across the Ridge',
         'The Lantern', 'A Message in the Morning', 'Home Again'],
    ],
    'coast': [
        ['Landfall', 'The Old Pier', 'Offshore', 'Storm Glass', 'Safe Harbour', 'High Water'],
        ['A Fresh Start', 'A Map of the Shore', 'The Crossing', 'Low Tide', 'A Night at Sea', 'Open Water'],
    ],
    'letters': [
        ['The Empty Envelope', 'Return Address', 'Special Delivery', 'Northbound', 'The Reply', 'Postmark'],
        ['Unsent', 'A Second Letter', 'Three Words', 'The Blue Stamp', 'A Familiar Hand', 'Tomorrow'],
    ],
    'signal': [
        ['Static', 'Channel One', 'Interference', 'A Voice in the Dark', 'Line of Sight', 'Call Sign'],
        ['Back on Air', 'The Relay', 'Dead Air', 'The Frequency', 'Last Call', 'The Other Side'],
    ],
}
EPISODES = {}
for show in SHOWS:
    for season in SEASONS[show['Id']]:
        EPISODES[season['Id']] = [
            item(f"{season['Id']}-e{number}", title, 'Episode', 24,
                 SeriesId=show['Id'], SeriesName=show['Name'], SeasonId=season['Id'],
                 ParentIndexNumber=season['IndexNumber'], IndexNumber=number)
            for number, title in enumerate(EPISODE_TITLES[show['Id']][season['IndexNumber']-1], 1)
        ]

RESUME = [MOVIES[0], EPISODES['forest-s1'][3], EPISODES['coast-s2'][1], MOVIES[1]]
for media, seconds in zip(RESUME, (984, 725, 189, 1022)):
    media['UserData'] = {'PlaybackPositionTicks': seconds * TICKS}
ITEMS = {entry['Id']: entry for entries in [MOVIES, SHOWS, *SEASONS.values(), *EPISODES.values()] for entry in entries}


def page(items, query):
    start = int(query.get('startIndex', ['0'])[0])
    limit = int(query.get('limit', [str(len(items))])[0])
    return {'Items': items[start:start + limit], 'TotalRecordCount': len(items)}


def response(path, query):
    if path == '/System/Info/Public':
        return {'Version': '12.4.0'}
    if path == '/UserViews':
        return page(LIBRARIES, query)
    if path == '/UserItems/Resume':
        return page(RESUME, query)
    if path == '/Shows/NextUp':
        return page([EPISODES['forest-s1'][4], EPISODES['coast-s2'][2]], query)
    parent = query.get('parentId', [''])[0]
    sections = {'movies': MOVIES[:4], 'series': SHOWS, 'animation': MOVIES[4:]}
    if path == '/Items/Latest':
        return sections.get(parent, MOVIES)[:4]
    if path == '/Items':
        term = query.get('searchTerm', [''])[0].casefold()
        items = sections.get(parent, MOVIES + SHOWS)
        if term:
            items = [entry for entry in ITEMS.values() if entry['Type'] != 'Season' and term in entry['Name'].casefold()]
        return page(items, query)
    parts = path.strip('/').split('/')
    if len(parts) == 3 and parts[0] == 'Shows':
        if parts[2] == 'Seasons':
            return page(SEASONS.get(parts[1], []), query)
        if parts[2] == 'Episodes':
            return page(EPISODES.get(query.get('seasonId', [''])[0], []), query)
    if len(parts) == 2 and parts[0] == 'Items':
        return ITEMS.get(parts[1])
    if len(parts) == 3 and parts[0] == 'Items' and parts[2] == 'Ancestors':
        return [LIBRARIES[1]]
    return None
