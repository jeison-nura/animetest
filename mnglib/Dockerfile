FROM node:24-alpine
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1 COREPACK_ENABLE_DOWNLOAD_PROMPT=0
RUN corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
# Inlined into the browser bundle, so it is fixed at build time.
ARG NEXT_PUBLIC_API_URL
RUN NEXT_PUBLIC_API_URL="$NEXT_PUBLIC_API_URL" pnpm build && chown -R node:node .next
USER node
EXPOSE 3000
CMD ["node_modules/.bin/next", "start"]
