// Copyright The Dagu Authors
// SPDX-License-Identifier: GPL-3.0-or-later

import { defineMessages } from './define';

// The sign-in of an agent CLI: the line before a run that names a CLI
// without one, and the sign-in that retries a step that failed for it.
export default defineMessages({
  en: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} has no model connection, API key, or sign-in on {host}.',
    'Sign in': 'Sign in',
    'Use a connection': 'Use a connection',
    'Sign in and retry': 'Sign in and retry',
    'Sign in {cli} and retry': 'Sign in {cli} and retry',
    '{cli} is signed in. The step retries once this dialog closes.':
      '{cli} is signed in. The step retries once this dialog closes.',
  },
  'zh-CN': {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} 在 {host} 上没有模型连接、API 密钥或登录。',
    'Sign in': '登录',
    'Use a connection': '使用模型连接',
    'Sign in and retry': '登录并重试',
    'Sign in {cli} and retry': '登录 {cli} 并重试',
    '{cli} is signed in. The step retries once this dialog closes.':
      '{cli} 已登录。关闭此对话框后将重试该步骤。',
  },
  ja: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} には {host} 上のモデル接続、API キー、サインインのいずれもありません。',
    'Sign in': 'サインイン',
    'Use a connection': 'モデル接続を使う',
    'Sign in and retry': 'サインインして再試行',
    'Sign in {cli} and retry': '{cli} にサインインして再試行',
    '{cli} is signed in. The step retries once this dialog closes.':
      '{cli} はサインイン済みです。このダイアログを閉じるとステップを再試行します。',
  },
  de: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} hat auf {host} weder eine Modellverbindung noch einen API-Schlüssel noch eine Anmeldung.',
    'Sign in': 'Anmelden',
    'Use a connection': 'Modellverbindung verwenden',
    'Sign in and retry': 'Anmelden und wiederholen',
    'Sign in {cli} and retry': '{cli} anmelden und wiederholen',
    '{cli} is signed in. The step retries once this dialog closes.':
      '{cli} ist angemeldet. Der Schritt wird wiederholt, sobald dieser Dialog geschlossen wird.',
  },
  fr: {
    '{cli} has no model connection, API key, or sign-in on {host}.':
      '{cli} n’a ni connexion de modèle, ni clé d’API, ni connexion sur {host}.',
    'Sign in': 'Se connecter',
    'Use a connection': 'Utiliser une connexion de modèle',
    'Sign in and retry': 'Se connecter et relancer',
    'Sign in {cli} and retry': 'Connecter {cli} et relancer',
    '{cli} is signed in. The step retries once this dialog closes.':
      '{cli} est connectée. L’étape sera relancée à la fermeture de cette boîte de dialogue.',
  },
});
