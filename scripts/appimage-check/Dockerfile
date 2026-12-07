# A bare Ubuntu with only what a desktop always provides to a program: the GPU driver stack, the keyboard
# layout data and one font. Any other library an AppImage needs has to be inside it.
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends \
      libgl1 libegl1 libgles2 libglx-mesa0 libgl1-mesa-dri libegl-mesa0 libgbm1 \
      fontconfig-config fonts-dejavu-core xkb-data \
    && rm -rf /var/lib/apt/lists/*
