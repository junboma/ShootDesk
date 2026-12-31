import test from 'node:test';
import assert from 'node:assert/strict';
import { feishuDocumentURL } from '../package/app/www/features.js';

test('套餐外部飞书链接只接受 HTTPS 飞书文档，拒绝脚本、伪装域名及凭据', () => {
  for (const path of ['docx','docs','wiki','sheets','base','mindnotes']) {
    assert.equal(feishuDocumentURL(`https://studio.feishu.cn/${path}/example`), `https://studio.feishu.cn/${path}/example`);
  }
  for (const raw of ['', undefined, 'javascript:alert(1)', 'http://studio.feishu.cn/docx/a', 'https://feishu.cn.evil.test/docx/a', 'https://me:secret@studio.feishu.cn/docx/a', 'https://studio.feishu.cn:8080/docx/a', 'https://studio.feishu.cn/']) {
    assert.equal(feishuDocumentURL(raw), '');
  }
});
