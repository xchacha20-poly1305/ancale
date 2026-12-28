FROM docker.io/headscale/headscale:0.29.9 AS headscale
FROM docker.io/tailscale/tailscale:v1.106.6 AS tailscale
FROM docker.io/library/debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    dbus-daemon python3-dbus xvfb xdotool imagemagick libgtk-4-1 \
    fonts-dejavu-core fonts-noto-cjk iproute2 zstd ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY --from=headscale /ko-app/headscale /usr/local/bin/headscale
COPY --from=tailscale /usr/local/bin/tailscaled /usr/local/bin/tailscaled

# The SSH terminal loads the Ghostty VT library at runtime.
ADD https://archive.archlinux.org/packages/l/libghostty-vt/libghostty-vt-1.1.0-1-x86_64.pkg.tar.zst /tmp/ghostty.pkg.tar.zst
ADD https://archive.archlinux.org/packages/h/highway/highway-1.4.0-1-x86_64.pkg.tar.zst /tmp/highway.pkg.tar.zst
ADD https://archive.archlinux.org/packages/s/simdutf/simdutf-9.3.3-1-x86_64.pkg.tar.zst /tmp/simdutf.pkg.tar.zst
RUN cd /tmp && printf '%s\n' \
    '8e252c91b81b8f9987ae36c1b3970bfb99a9cf6b4402baff54839ec0f0fc8071  ghostty.pkg.tar.zst' \
    '1695affe5d6174380504a42b0808b1ca638e95b265fa15bc80e6d6e9875ba993  highway.pkg.tar.zst' \
    '467877939c1cb41d40b7c8b6621d7c79d5743a09ac766f0244c45f6c8fdc58b6  simdutf.pkg.tar.zst' | sha256sum -c - \
    && tar --zstd -xOf ghostty.pkg.tar.zst usr/lib/libghostty-vt.so.1.1.0 > /usr/local/lib/libghostty-vt.so \
    && tar --zstd -xOf highway.pkg.tar.zst usr/lib/libhwy.so.1.4.0 > /usr/local/lib/libhwy.so.1 \
    && tar --zstd -xOf simdutf.pkg.tar.zst usr/lib/libsimdutf.so.37.0.0 > /usr/local/lib/libsimdutf.so.37 \
    && ldconfig && rm *.pkg.tar.zst \
    && python3 -c 'import ctypes; ctypes.CDLL("/usr/local/lib/libghostty-vt.so")'
