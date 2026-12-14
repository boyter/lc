# Validator image for scripts/spdxcheck.sh: the official SPDX tools,
# pinned. Nothing here is installed on the host. The container built from
# this image runs with --network none: only this build touches the
# network. Every download is checked against a sha256 pinned below; when
# a version moves, move the hash in the same commit.

FROM python:3.12-slim-bookworm

# spdx/tools-java, the reference implementation. The release is a zip
# holding several jars; the build checks the zip and the runnable jar.
ARG TOOLS_JAVA_VERSION=2.0.7
ARG TOOLS_JAVA_ZIP_SHA256=2dc63c3399c5178058b1be8a3de6f13b9f24981cd86c4292ef98f4a7e90de36d
ARG TOOLS_JAVA_JAR_SHA256=bf99a8b2ffbea238c1451c6b4be568870f18b4aac93d0dbff755f2b0b7ce43f3

# spdx/tools-python, a second opinion from different code, and the JSON
# schema checker used for the SPDX 2.3 JSON schema.
ARG SPDX_TOOLS_VERSION=0.8.5
ARG JSONSCHEMA_VERSION=4.25.1

# The SPDX 2.3 JSON schema, at a fixed tag of spdx/spdx-spec.
ARG SPDX_SPEC_REF=v2.3.1
ARG SPDX_SCHEMA_SHA256=4126dc29f15e92feec92e9622f4939131ad58b125d6f578aa93e980a6e6f3212

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      openjdk-17-jre-headless curl unzip ca-certificates \
 && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL -o /tmp/tools-java.zip \
      "https://github.com/spdx/tools-java/releases/download/v${TOOLS_JAVA_VERSION}/tools-java-${TOOLS_JAVA_VERSION}.zip" \
 && echo "${TOOLS_JAVA_ZIP_SHA256}  /tmp/tools-java.zip" | sha256sum -c - \
 && unzip -q -d /opt/tools-java /tmp/tools-java.zip \
      "tools-java-${TOOLS_JAVA_VERSION}-jar-with-dependencies.jar" \
 && echo "${TOOLS_JAVA_JAR_SHA256}  /opt/tools-java/tools-java-${TOOLS_JAVA_VERSION}-jar-with-dependencies.jar" \
      | sha256sum -c - \
 && rm /tmp/tools-java.zip \
 && ln -s "/opt/tools-java/tools-java-${TOOLS_JAVA_VERSION}-jar-with-dependencies.jar" \
      /opt/tools-java/verify.jar

RUN pip install --no-cache-dir \
      "spdx-tools==${SPDX_TOOLS_VERSION}" \
      "jsonschema==${JSONSCHEMA_VERSION}"

RUN curl -fsSL -o /opt/spdx-schema.json \
      "https://raw.githubusercontent.com/spdx/spdx-spec/${SPDX_SPEC_REF}/schemas/spdx-schema.json" \
 && echo "${SPDX_SCHEMA_SHA256}  /opt/spdx-schema.json" | sha256sum -c -

# The image holds only the pinned tools. checks.py and the exception id
# list are bind-mounted read-only by scripts/spdxcheck.sh at run time,
# so an edit to a check or a refreshed licence list needs no rebuild.

WORKDIR /work
