# syntax=docker/dockerfile:1

# Mirrors simc's own Dockerfile, including its PGO training run, which makes sims about 15% faster.
# SIMC_PGO=false skips it: results are identical; the binary is just slower.
FROM alpine:3.25 AS build
ARG SIMC_COMMIT
ARG SIMC_BRANCH
ARG SIMC_PGO=true
# Only simc's armory and Wowhead imports use the network, and nothing here uses them. Without networking simc doesn't
# link libcurl, so the sim runner has no HTTP client a job document could make it use.
ENV SC_NO_NETWORKING=1
RUN apk --no-cache add clang-dev compiler-rt g++ llvm make
ADD --unpack=true https://github.com/simulationcraft/simc/archive/${SIMC_COMMIT}.tar.gz /src
WORKDIR /src/simc-${SIMC_COMMIT}
# The archive has no .git, so the Makefile can't stamp the revision and branch that simc reports in its JSON output.
RUN opts="-Os -mtune=generic -DSC_GIT_REV=\\\"$(echo "$SIMC_COMMIT" | cut -c1-7)\\\" -DSC_GIT_BRANCH=\\\"${SIMC_BRANCH}\\\"" && \
    if [ "$SIMC_PGO" = true ]; then \
      make -C engine release CXX=clang++ -j "$(nproc)" LTO_THIN=1 LLVM_PGO_GENERATE=1 OPTS+="$opts" && \
      LLVM_PROFILE_FILE="code-%p.profraw" ./engine/simc profiles/CI.simc single_actor_batch=1 iterations=100 output=/dev/null && \
      llvm-profdata merge -output=engine/code.profdata code-*.profraw && \
      make -C engine clean && \
      make -C engine release CXX=clang++ -j "$(nproc)" LTO_THIN=1 LLVM_PGO_USE=./code.profdata OPTS+="$opts"; \
    else \
      make -C engine release CXX=clang++ -j "$(nproc)" LTO_THIN=1 OPTS+="$opts"; \
    fi && \
    cp engine/simc /simc

# simc is GPL-3.0: conveying the binary requires its license, third-party notices, and directions to the
# corresponding source, which includes this recipe.
COPY simc.Dockerfile /licenses/
RUN cp COPYING LICENSE.* README.md /licenses/ && \
    cat > /licenses/SOURCE <<EOF
SimulationCraft is free software under the GNU General Public License v3; see COPYING.
Third-party notices are in README.md (External Libraries) and LICENSE.*.

Corresponding source: https://github.com/simulationcraft/simc/archive/${SIMC_COMMIT}.tar.gz
Built unmodified by simc.Dockerfile in this directory, with build argument SIMC_COMMIT=${SIMC_COMMIT}.
EOF

FROM alpine:3.25
RUN apk --no-cache add libgcc libstdc++
COPY --from=build /simc /usr/local/bin/simc
COPY --from=build /licenses /usr/share/licenses/simc
ENTRYPOINT ["simc"]
