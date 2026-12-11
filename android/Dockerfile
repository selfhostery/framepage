# The Android build environment: a JDK and the Android SDK, nothing else, so
# the app builds and its tests run without installing anything on the machine.
# Gradle itself comes from the wrapper (gradlew) into the cache volume of
# android/compose.yaml. docs/android.md explains how to use it.
FROM eclipse-temurin:21-jdk-noble

ENV ANDROID_HOME=/opt/android-sdk
ENV PATH=$PATH:/opt/android-sdk/cmdline-tools/latest/bin:/opt/android-sdk/platform-tools

# The command-line tools (sdkmanager), checked against the checksum of the
# file Google publishes.
ARG CMDLINE_TOOLS=commandlinetools-linux-17093898_latest.zip
ARG CMDLINE_TOOLS_SHA256=c71a5ad028f8cd0ed744b0876beb0007f93d082a7ba3e215685bb2b6420da9d3
RUN apt-get update \
 && apt-get install -y --no-install-recommends unzip \
 && rm -rf /var/lib/apt/lists/* \
 && curl -fsSLo /tmp/tools.zip "https://dl.google.com/android/repository/${CMDLINE_TOOLS}" \
 && echo "${CMDLINE_TOOLS_SHA256}  /tmp/tools.zip" | sha256sum -c - \
 && mkdir -p "$ANDROID_HOME/cmdline-tools" \
 && unzip -q /tmp/tools.zip -d "$ANDROID_HOME/cmdline-tools" \
 && mv "$ANDROID_HOME/cmdline-tools/cmdline-tools" "$ANDROID_HOME/cmdline-tools/latest" \
 && rm /tmp/tools.zip

# The platform the app compiles against and the build tools (android/app/build.gradle.kts).
RUN yes | sdkmanager --licenses > /dev/null \
 && sdkmanager --install "platforms;android-37.1" "build-tools;37.0.0" "platform-tools" > /dev/null \
 # The build runs as the developer's user (compose.yaml), so the SDK must be
 # writable for the parts Gradle adds by itself, and the cache folder is the
 # starting point of the cache volume.
 && chmod -R a+rwX "$ANDROID_HOME" \
 && mkdir -p /cache && chmod 1777 /cache

WORKDIR /src/android
