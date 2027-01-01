import { defineConfig } from 'orval'

export default defineConfig({
  api: {
    output: {
      mode: 'single',
      target: './src/generated/api.ts',
      schemas: './src/generated/models',
      client: 'fetch',
      clean: true,
      baseUrl: { getBaseUrlFromSpecification: true },
      formatter: 'oxfmt',
    },
    input: {
      target: '../backend/api/openapi.json',
    },
  },
})
