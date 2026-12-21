FROM hexpm/elixir:1.14.5-erlang-25.3.2.12-debian-bullseye-20240513-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential git curl ca-certificates gnupg postgresql-client \
    && curl -fsSL https://deb.nodesource.com/setup_18.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

RUN mix local.hex --force && mix local.rebar --force

COPY mix.exs mix.lock ./
RUN mix deps.get && mix deps.compile

COPY assets/package.json ./assets/
RUN npm install --prefix assets

COPY . .

RUN mkdir -p priv/static/study_pgn priv/static/images/opening priv/mnesia \
    && npm run deploy --prefix assets \
    && mix compile

EXPOSE 4000

CMD ["sh", "-c", "until pg_isready -h db -U postgres; do sleep 1; done && mix ecto.create && mix ecto.migrate && (mix run priv/repo/seeds.exs || true) && mix phx.server"]
