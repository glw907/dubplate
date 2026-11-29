/**
 * The comment and async-style lint for `web/src`, run by `npm run check`
 * after svelte-check. TSDoc governs every doc comment (ts-conventions),
 * and W10.2's "async/await only" holds through a ban on `.then`.
 * Neither rule set reads the type graph, so the parser runs without a
 * `project` and the lint stays fast.
 */
import jsdoc from 'eslint-plugin-jsdoc';
import tsdoc from 'eslint-plugin-tsdoc';
import tseslint from 'typescript-eslint';
import svelteParser from 'svelte-eslint-parser';

// A comment is read in monospace and typed and searched from a
// keyboard with no em dash key, so the character stays out of comments.
const houseComments = {
  rules: {
    'no-em-dash-in-comments': {
      meta: { type: 'problem', docs: { description: 'Disallow the em dash in code comments.' } },
      create(context) {
        return {
          Program() {
            for (const comment of context.sourceCode.getAllComments()) {
              if (comment.value.includes('—')) {
                context.report({ loc: comment.loc, message: 'No em dash in comments. Use a period, a comma, or parentheses.' });
              }
            }
          }
        };
      }
    }
  }
};

const NO_THEN = {
  selector: "CallExpression[callee.type='MemberExpression'][callee.property.name='then']",
  message: 'Use async/await, not .then (W10.2).'
};

// The rules a `.svelte` script block shares with a `.ts` module.
const sharedRules = {
  'house/no-em-dash-in-comments': 'error',
  'jsdoc/no-types': 'error',
  'tsdoc/syntax': 'error',
  'no-restricted-syntax': ['error', NO_THEN]
};

const TS_FILES = ['src/**/*.ts'];

export default [
  { files: TS_FILES, ...jsdoc.configs['flat/recommended-typescript-error'] },
  {
    files: TS_FILES,
    languageOptions: { parser: tseslint.parser },
    plugins: { jsdoc, tsdoc, house: houseComments },
    rules: {
      ...sharedRules,
      'jsdoc/check-param-names': 'error',
      // A doc states the contract, so these rules, which ask for a tag
      // restating each parameter and the return type, stay off.
      'jsdoc/require-jsdoc': 'off',
      'jsdoc/require-param': 'off',
      'jsdoc/require-returns': 'off',
      'jsdoc/require-param-description': 'off',
      'jsdoc/require-returns-description': 'off',
      // TSDoc rejects the `{Type}` these two ask for.
      'jsdoc/require-throws-type': 'off',
      'jsdoc/require-yields': 'off'
    }
  },
  {
    files: ['src/**/*.svelte'],
    languageOptions: {
      parser: svelteParser,
      parserOptions: { parser: tseslint.parser }
    },
    plugins: { jsdoc, tsdoc, house: houseComments },
    rules: sharedRules
  }
];
