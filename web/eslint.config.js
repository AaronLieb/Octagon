import js from '@eslint/js';
import jestDom from 'eslint-plugin-jest-dom';
import reactHooks from 'eslint-plugin-react-hooks';
import testingLibrary from 'eslint-plugin-testing-library';
import globals from 'globals';
import tseslint from 'typescript-eslint';

export default tseslint.config(
  { ignores: ['build', 'coverage', 'node_modules', 'test-results', 'playwright-report'] },
  {
    files: ['**/*.{ts,tsx,js}'],
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    languageOptions: { globals: globals.browser },
    plugins: { 'react-hooks': reactHooks },
    rules: {
      // Only these two of react-hooks' rules: its recommended set also checks
      // code for the React Compiler (purity, refs, set-state-in-effect,
      // immutability), which this app doesn't use.
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'error',
      // `const { [id]: _, ...rest } = obj` is how a key is dropped from state.
      '@typescript-eslint/no-unused-vars': ['error', { ignoreRestSiblings: true }],
    },
  },
  {
    files: ['e2e/**/*.ts', 'playwright.config.ts'],
    languageOptions: { globals: globals.node },
    rules: {
      // Playwright's fixtures are functions that call `use`, not React hooks, and take `{}` when they need none.
      'react-hooks/rules-of-hooks': 'off',
      'no-empty-pattern': 'off',
    },
  },
  {
    files: ['src/**/*.test.{ts,tsx}', 'src/setupTests.ts'],
    extends: [testingLibrary.configs['flat/react'], jestDom.configs['flat/recommended']],
    languageOptions: { globals: globals.vitest },
    rules: {
      // Tests fake fetch with partial Responses and read request bodies
      // loosely: typing every fake in full would add casts, not safety.
      '@typescript-eslint/no-explicit-any': 'off',
      // `await act(async () => …)`, around an event or around nothing, is how
      // these tests let fetch fakes' promises settle under fake timers. The
      // rule takes every act() around Testing Library calls to be redundant.
      'testing-library/no-unnecessary-act': 'off',
      // The bracket view and the set lists show state only through classes
      // and data attributes (highlighted, predicted, found, has-call, data-set),
      // with no role or label to query by, so tests read them from the DOM.
      'testing-library/no-node-access': 'off',
    },
  },
  {
    files: ['vite.config.ts', 'eslint.config.js'],
    languageOptions: { globals: globals.node },
  },
);
