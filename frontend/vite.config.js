import { defineConfig, transformWithOxc } from 'vite';
import react from '@vitejs/plugin-react';

// Allow CRA-style JSX syntax inside src/**/*.js files without renaming every module.
const jsxInJsPlugin = {
  name: 'syncwave-jsx-in-js',
  enforce: 'pre',
  async transform(code, id) {
    const cleanId = id.split('?')[0];
    if (!cleanId.endsWith('.js') || !cleanId.includes('/src/') && !cleanId.includes('\\src\\')) {
      return null;
    }
    return transformWithOxc(code, cleanId, {
      lang: 'jsx',
      jsx: { runtime: 'automatic' },
    });
  },
};

export default defineConfig({
  plugins: [jsxInJsPlugin, react()],
  envPrefix: ['VITE_', 'REACT_APP_'],
  publicDir: 'public',
  server: {
    port: 3000,
    strictPort: false,
  },
  build: {
    outDir: 'build',
    emptyOutDir: true,
    sourcemap: false,
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./src/setupTests.js'],
  },
});
