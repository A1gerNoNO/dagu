// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import { defineMessages } from './define';

// The line before a run that names an agent CLI without a sign-in.
export default defineMessages({
  en: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} has no model connection, API key, or sign-in on {host}.',
    'Sign in': 'Sign in',
    'Use a connection': 'Use a connection',
  },
  'zh-CN': {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} 在 {host} 上没有模型连接、API 密钥或登录。',
    'Sign in': '登录',
    'Use a connection': '使用模型连接',
  },
  ja: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} には {host} 上のモデル接続、API キー、サインインのいずれもありません。',
    'Sign in': 'サインイン',
    'Use a connection': 'モデル接続を使う',
  },
  de: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} hat auf {host} weder eine Modellverbindung noch einen API-Schlüssel noch eine Anmeldung.',
    'Sign in': 'Anmelden',
    'Use a connection': 'Modellverbindung verwenden',
  },
  fr: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} n’a ni connexion de modèle, ni clé d’API, ni connexion sur {host}.',
    'Sign in': 'Se connecter',
    'Use a connection': 'Utiliser une connexion de modèle',
  },
});
