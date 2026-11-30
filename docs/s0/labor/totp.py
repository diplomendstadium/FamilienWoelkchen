"""RFC-6238-TOTP (SHA1, 6 Stellen, 30 s) für Labortests: python3 -I totp.py BASE32"""
import base64, hmac, struct, sys, time
k = base64.b32decode(sys.argv[1].upper() + "=" * (-len(sys.argv[1]) % 8))
h = hmac.new(k, struct.pack(">Q", int(time.time()) // 30), "sha1").digest()
o = h[-1] & 15
print("%06d" % ((struct.unpack(">I", h[o:o + 4])[0] & 0x7FFFFFFF) % 1000000))
