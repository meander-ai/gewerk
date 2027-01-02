FROM docker.io/library/node:22.24.0-bookworm-slim

# Der Buildkontext ist das Repo-Root (siehe Makefile), nicht nur storybook/.
WORKDIR /workspace/storybook

COPY storybook/package.json storybook/package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY storybook/.storybook ./.storybook
COPY storybook/src ./src
COPY storybook/visual ./visual
COPY internal/ui/static /workspace/internal/ui/static
COPY internal/ui/*.html /workspace/internal/ui/
COPY docs/design-tokens/gewerk.tokens.json /workspace/docs/design-tokens/gewerk.tokens.json

EXPOSE 6006
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]
