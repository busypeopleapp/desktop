import { defineConfig } from 'eslint/config';

import { config } from '@busypeople/eslint-config/base';

export default defineConfig([{ ignores: ['bindings'] }, config]);
