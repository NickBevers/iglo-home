"""Small original cover images for the offline demo."""

import hashlib
import math
import struct
import zlib
from functools import lru_cache


@lru_cache(maxsize=32)
def cover(name, shape='poster'):
    width, height = {'poster': (216, 324), 'square': (256, 256), 'wide': (320, 180)}[shape]
    seed = hashlib.sha256(name.encode()).digest()
    color = [82 + channel % 142 for channel in seed[:3]]
    focal_x = .32 + .38 * seed[3] / 255
    focal_y = .27 + .24 * seed[4] / 255
    rings = 22 + seed[5] % 41
    raw = bytearray()
    for row in range(height):
        y = row / height
        raw.append(0)
        for column in range(width):
            x = column / width
            distance = math.hypot((x - focal_x) * 1.15, y - focal_y)
            arc = math.sin(distance * rings)
            horizon = math.sin(x * 13 + seed[4]) * .05 + y
            light = .12 + .56 * max(0, 1 - distance * 1.5) + .13 * max(0, arc)
            if distance < .12:
                light += .26
            if horizon > .64:
                light *= .53
            noise = ((row * 73 ^ column * 127) % 17) / 17
            raw.extend(min(255, int(c * light + noise * 12)) for c in color)

    def chunk(name, data):
        return struct.pack('!I', len(data)) + name + data + struct.pack('!I', zlib.crc32(name + data))

    header = struct.pack('!2I5B', width, height, 8, 2, 0, 0, 0)
    return b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', header) + chunk(b'IDAT', zlib.compress(raw)) + chunk(b'IEND', b'')
