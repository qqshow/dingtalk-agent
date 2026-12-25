/* 钉钉助手 — 年度总结: a full-screen story of the year in cards, a letter
   (AI or built-in) and a share image without any names. Loaded before
   app.js; uses its helpers ($, esc, api, toast, icon, go) only at run time. */

const YR = { data: null, idx: 0, slides: [], year: 0, timer: 0 };

function yrNum(n) { return (n || 0).toLocaleString('zh-CN'); }
function yrWan(n) {
  if (n < 10000) return { v: yrNum(n), u: '' };
  return { v: (n / 10000).toFixed(1).replace(/\.0$/, ''), u: '万' };
}
function yrDate(s) { if (!s) return ''; const [, m, d] = s.split('-'); return `${+m} 月 ${+d} 日`; }
function yrHourText(h) {
  const part = h < 6 ? '凌晨' : h < 9 ? '早上' : h < 12 ? '上午' : h < 14 ? '中午' : h < 18 ? '下午' : '晚上';
  return `${part} ${h > 12 ? h - 12 : h} 点`;
}
function yrMinutes(m) { return m < 60 ? `${Math.max(1, m)} 分钟` : `${(m / 60).toFixed(1).replace(/\.0$/, '')} 小时`; }

// Big number that counts up when its slide is shown.
function yrBig(n, unit = '', fmt = 'int') {
  return `<div class="yr-big"><b data-count="${n}" data-fmt="${fmt}">${fmt === 'wan' ? yrWan(n).v : yrNum(n)}</b>${unit ? `<span>${unit}</span>` : ''}</div>`;
}

function yrBars(values, labels, opts = {}) {
  const peak = Math.max(1, ...values);
  return `<div class="yr-bars ${opts.cls || ''}">${values.map((v, i) => `
    <div class="yr-bar ${opts.hi === i ? 'hi' : ''} ${opts.dim && opts.dim(i) ? 'dim' : ''}" title="${esc(labels[i])}：${v}">
      <i style="height:${Math.max(v ? 4 : 0, Math.round(v / peak * 100))}%"></i>${opts.showLabel === false ? '' : `<small>${esc(opts.short ? opts.short(i) : labels[i])}</small>`}</div>`).join('')}</div>`;
}

const YR_MONTHS = Array.from({ length: 12 }, (_, i) => `${i + 1} 月`);

function yrCoverageNote(r) {
  const c = r.coverage;
  if (!c.from) return '本机没有找到这一年的聊天记录，以下只统计了日程。';
  const span = c.from === c.to ? `${+c.from.slice(5)} 月` : `${+c.from.slice(5)}–${+c.to.slice(5)} 月`;
  return c.partial
    ? `聊天数据来自本机 ${span}的记录（钉钉电脑端只保存本机同步过的消息），会议为全年数据。`
    : `数据截至 ${r.data_as_of.slice(0, 10)}，全部来自本机，不会上传。`;
}

// ------------------------------------------------------------------ slides
function yrBuildSlides(d) {
  const r = d.review, m = r.messages, at = r.mentions, so = r.social, rh = r.rhythm, mt = r.meetings;
  const name = r.me.name || '你';
  const S = [];
  const add = (key, theme, html) => S.push({ key, theme, html });
  const span = r.coverage.from && r.coverage.partial ? `${+r.coverage.from.slice(5)} 月以来，` : '这一年，';

  add('cover', 't-cover', `
    <div class="yr-kicker">钉钉助手 · 年度总结</div>
    <div class="yr-year">${r.year}</div>
    <h2>${esc(name)}，这一年辛苦了</h2>
    <p class="yr-lead">${r.in_progress ? `这一年还没结束，先回头看看走过的路。` : `一起回顾你在钉钉上的这一年。`}</p>
    <p class="yr-note">${esc(yrCoverageNote(r))}</p>
    <button class="yr-start" data-yr-next>开始回顾 →</button>`);

  if (m.sent > 0) {
    const novel = m.chars >= 100000 ? `差不多是 ${(m.chars / 200000).toFixed(1).replace(/\.0$/, '')} 本 20 万字的长篇小说`
      : m.chars >= 5000 ? `差不多 ${Math.round(m.chars / 1000)} 篇千字短文` : '';
    const cw = yrWan(m.chars);
    add('words', 't-blue', `
      <div class="yr-kicker">${span}你说过的话</div>
      ${yrBig(m.sent, '条消息')}
      <p class="yr-line">一共敲下 <em data-count="${m.chars}" data-fmt="wan">${cw.v}</em>${cw.u}字${novel ? `，${novel}` : ''}。</p>
      <div class="yr-chips">
        <span><b>${yrNum(m.active_days)}</b> 天在线</span>
        <span><b>${yrNum(m.received)}</b> 条收到的消息</span>
        ${m.quotes ? `<span><b>${yrNum(m.quotes)}</b> 次引用回复</span>` : ''}
      </div>`);
  }

  if (at.of_me > 0) {
    const rate = Math.round(at.reply_rate * 100);
    add('needed', 't-orange', `
      <div class="yr-kicker">被需要的感觉</div>
      ${yrBig(at.of_me, '次被 @')}
      <p class="yr-line">${at.replied ? `其中 <em>${yrNum(at.replied)}</em> 次你都做了回应${at.median_reply_minutes ? `，一般 <em>${yrMinutes(at.median_reply_minutes)}</em> 内就回复了` : ''}。` : '每一次 @，都是有人在等你。'}</p>
      ${rate ? `<div class="yr-meter"><i style="width:${rate}%"></i><span>24 小时内回复率 ${rate}%</span></div>` : ''}
      ${at.top_by && at.top_by.length ? `<div class="yr-sub">最常 @ 你的人</div><div class="yr-chips">${at.top_by.map(p => `<span>${esc(p.name)} <b>${p.count}</b></span>`).join('')}</div>` : ''}
      ${at.by_me ? `<p class="yr-small yr-gap">你也 @ 了别人 ${yrNum(at.by_me)} 次，把事情交到对的人手里。</p>` : ''}`);
  }

  if (so.people > 0) {
    add('people', 't-green', `
      <div class="yr-kicker">一起做事的人</div>
      ${yrBig(so.people, '位同事')}
      <p class="yr-line">你在 <em>${yrNum(so.groups)}</em> 个群里发过言或被 @${so.projects ? `，参与了 <em>${so.projects}</em> 个项目` : ''}${so.new_groups ? `，新加入 <em>${so.new_groups}</em> 个群` : ''}。</p>
      ${so.top_people && so.top_people.length ? `<div class="yr-sub">和你聊得最多的</div><div class="yr-chips">${so.top_people.slice(0, 5).map(p => `<span>${esc(p.name)}</span>`).join('')}</div>` : ''}
      ${so.top_groups && so.top_groups.length ? `<div class="yr-sub">你最活跃的群</div><div class="yr-chips">${so.top_groups.slice(0, 3).map(g => `<span>${esc(g.name)} <b>${g.count}</b></span>`).join('')}</div>` : ''}`);
  }

  if (mt.available && mt.count > 0) {
    const hours = Math.round(mt.minutes / 60);
    const busiestMonth = mt.monthly.indexOf(Math.max(...mt.monthly));
    add('meetings', 't-purple', `
      <div class="yr-kicker">开过的会</div>
      ${yrBig(mt.count, '场会议')}
      <p class="yr-line">一共约 <em>${yrNum(hours)}</em> 小时，相当于连续开了 <em>${Math.max(1, Math.round(hours / 8))}</em> 个工作日的会。</p>
      <div class="yr-chips">
        <span><b>${mt.days_with_meetings}</b> 天有会</span>
        ${mt.organized ? `<span>你组织了 <b>${mt.organized}</b> 场</span>` : ''}
        ${mt.video ? `<span><b>${mt.video}</b> 场视频会议</span>` : ''}
        ${mt.busiest_day && mt.busiest_day.count > 1 ? `<span>${yrDate(mt.busiest_day.date)}一天 <b>${mt.busiest_day.count}</b> 场</span>` : ''}
      </div>
      ${yrBars(mt.monthly, YR_MONTHS, { hi: busiestMonth, short: i => i + 1 })}`);
  }

  if (m.sent > 0) {
    const hrs = rh.hourly.map((_, h) => `${h}:00`);
    const c0 = r.coverage.from ? +r.coverage.from.slice(5) - 1 : 0; // months before the data starts are left out
    add('rhythm', 't-teal', `
      <div class="yr-kicker">你的节奏</div>
      <h2 class="yr-h">最投入的时刻是<br><em>${yrHourText(rh.peak_hour)}</em></h2>
      ${yrBars(rh.hourly, hrs, { hi: rh.peak_hour, cls: 'hours', short: h => (h % 3 === 0 ? h : '') })}
      ${rh.first_msg ? `<p class="yr-line">工作日通常 <em>${rh.first_msg}</em> 开始回消息，<em>${rh.last_msg}</em> 之后渐渐安静下来。</p>` : ''}
      ${rh.earliest ? `<div class="yr-chips"><span>今年最早的一条消息：${yrDate(rh.earliest.date)} <b>${rh.earliest.time}</b></span></div>` : ''}
      ${rh.busiest_month ? `<p class="yr-line yr-gap">最忙的是 <em>${rh.busiest_month} 月</em>，那个月你发出 ${yrNum(m.monthly_sent[rh.busiest_month - 1])} 条消息。</p>` : ''}
      ${yrBars(m.monthly_sent.slice(c0), YR_MONTHS.slice(c0), { hi: rh.busiest_month - 1 - c0, short: i => i + 1 + c0 })}`);
  }

  const hl = [];
  if (rh.busiest_day) hl.push(`<div class="yr-hl"><small>最忙的一天</small><b>${yrDate(rh.busiest_day.date)}</b><span>发出 ${rh.busiest_day.count} 条消息</span></div>`);
  if (rh.longest_streak > 1) hl.push(`<div class="yr-hl"><small>最长连续在线</small><b>${rh.longest_streak} 天</b><span>从 ${yrDate(rh.streak_from)}开始</span></div>`);
  if (m.files) hl.push(`<div class="yr-hl"><small>分享的文件</small><b>${yrNum(m.files)} 个</b><span>资料都在你这儿</span></div>`);
  if (m.images) hl.push(`<div class="yr-hl"><small>发出的图片</small><b>${yrNum(m.images)} 张</b><span>一图胜千言</span></div>`);
  if (m.calls) hl.push(`<div class="yr-hl"><small>语音和视频通话</small><b>${yrNum(m.calls)} 次</b><span>说清楚比打字快</span></div>`);
  if (mt.longest_minutes >= 120) hl.push(`<div class="yr-hl"><small>最长的一场会</small><b>${yrMinutes(mt.longest_minutes)}</b><span>坚持到了最后</span></div>`);
  if (hl.length) add('highlights', 't-pink', `<div class="yr-kicker">高光时刻</div><h2 class="yr-h">这些瞬间，值得记住</h2><div class="yr-hls">${hl.slice(0, 6).join('')}</div>`);

  const care = [];
  const lateHour = rh.latest ? +rh.latest.time.slice(0, 2) : 12;
  if (rh.latest && (lateHour >= 22 || lateHour < 4)) care.push(`<span>最晚的一条消息：${yrDate(rh.latest.date)} <b>${rh.latest.time}</b></span>`);
  if (rh.late_nights) care.push(`<span><b>${rh.late_nights}</b> 个深夜还在回消息</span>`);
  if (rh.weekend_days) care.push(`<span><b>${rh.weekend_days}</b> 个周末打开过钉钉</span>`);
  if (r.leave.days) care.push(`<span>休了 <b>${r.leave.days}</b> 天假</span>`);
  if (m.sent > 0) {
    const busy = rh.late_nights >= 10 || rh.weekend_days >= 20;
    add('care', 't-night', `
      <div class="yr-kicker">也要照顾好自己</div>
      <h2 class="yr-h">${busy ? '辛苦了' : '张弛有度'}</h2>
      ${care.length ? `<div class="yr-chips col">${care.join('')}</div>` : ''}
      <p class="yr-line">${busy ? '工作永远做不完，身体只有一个。新的一年，愿你按时下班，把夜晚和周末留给自己和家人。'
        : '能把工作和生活安排得有条不紊，本身就是一种了不起的能力。新的一年，继续保持这份节奏。'}</p>`);
  }

  const ag = r.agent;
  if (ag.todos_done || ag.daily_reports || ag.weekly_reports || ag.monthly_reports) {
    add('assistant', 't-blue', `
      <div class="yr-kicker">钉钉助手陪你做的事</div>
      ${ag.todos_done ? yrBig(ag.todos_done, '项待办已完成') : yrBig(ag.daily_reports, '篇日报')}
      <div class="yr-chips">
        ${ag.todos_created ? `<span>记下 <b>${ag.todos_created}</b> 项待办</span>` : ''}
        ${ag.daily_reports ? `<span><b>${ag.daily_reports}</b> 篇日报</span>` : ''}
        ${ag.weekly_reports ? `<span><b>${ag.weekly_reports}</b> 篇周报</span>` : ''}
        ${ag.monthly_reports ? `<span><b>${ag.monthly_reports}</b> 篇月报</span>` : ''}
      </div>
      <p class="yr-line">每一件被记下、被跟进、被完成的事，都在让工作更轻松一点。</p>`);
  }

  const [t0, ...tRest] = r.titles;
  add('title', 't-gold', `
    <div class="yr-kicker">你的年度称号</div>
    <div class="yr-badge">${esc(t0.name)}</div>
    <p class="yr-line">${esc(t0.why)}</p>
    ${tRest.length ? `<div class="yr-sub">同时也是</div><div class="yr-chips">${tRest.map(t => `<span title="${esc(t.why)}">${esc(t.name)}</span>`).join('')}</div>` : ''}`);

  add('letter', 't-letter', yrLetterHTML(d));
  add('share', 't-cover', `
    <div class="yr-kicker">${r.year} 年度总结</div>
    <h2 class="yr-h">保存下来，分享给同事</h2>
    <p class="yr-small">图片里不包含任何人名和群名。</p>
    <div class="yr-share"><canvas id="yrCanvas" width="1080" height="1440"></canvas></div>
    <div class="yr-actions"><button class="btn btn-primary" id="yrSave">${icon('download')}保存图片</button>
      <button class="btn" id="yrAgain">再看一遍</button></div>`);
  return S;
}

function yrLetterHTML(d) {
  const l = d.letter;
  const src = l.source === 'ai' ? `AI 寄语${l.model ? ' · ' + esc(l.model) : ''}` : '钉钉助手寄语';
  const btn = d.ai_ready
    ? `<button class="btn btn-sm" id="yrLetterAI">${icon('spark')}${l.source === 'ai' ? '换一句' : '让 AI 写一句'}</button>`
    : `<a class="yr-small" href="#/settings">在设置中接入 AI，可以收到一句 AI 寄语</a>`;
  return `<div class="yr-kicker">写给你的一句话</div>
    <blockquote class="yr-quote" id="yrLetter">${esc(l.text)}</blockquote>
    <div class="yr-letter-foot"><span>${src}</span>${btn}</div>`;
}

// ------------------------------------------------------------------- view
async function viewYear(r, alive) {
  const view = $('#view');
  const year = r.params.get('year') || '';
  view.innerHTML = `<div class="yr" id="yr"><div class="yr-loading"><span class="spinner"></span>正在统计这一年的数据…</div></div>`;
  let d;
  try {
    d = await api(`/api/year-review${year ? `?year=${encodeURIComponent(year)}` : ''}`);
  } catch (e) {
    if (!alive()) return;
    $('#yr').innerHTML = `<div class="yr-loading">加载失败：${esc(e.message)}<br><a href="#/report">返回工作台</a></div>`;
    return;
  }
  if (!alive()) return;
  YR.data = d;
  YR.year = d.review.year;
  YR.slides = yrBuildSlides(d);
  YR.idx = Math.min(+(r.params.get('p') || 0) || 0, YR.slides.length - 1);
  yrRenderShell();
  yrShow(YR.idx);
}

function yrRenderShell() {
  const now = new Date().getFullYear();
  const years = [now, now - 1, now - 2];
  $('#yr').innerHTML = `
    <div class="yr-top">
      <div class="yr-progress">${YR.slides.map((_, i) => `<i data-i="${i}"><b></b></i>`).join('')}</div>
      <div class="yr-tools">
        <select class="yr-year-pick" id="yrYear" title="选择年份">${years.map(y => `<option value="${y}" ${y === YR.year ? 'selected' : ''}>${y} 年</option>`).join('')}</select>
        <button class="yr-close" id="yrClose" title="关闭 (Esc)">✕</button>
      </div>
    </div>
    <div class="yr-stage" id="yrStage"></div>
    <button class="yr-nav prev" id="yrPrev" title="上一页 (←)">‹</button>
    <button class="yr-nav next" id="yrNext" title="下一页 (→)">›</button>`;
  $('#yrClose').onclick = () => go('#/report');
  $('#yrPrev').onclick = () => yrShow(YR.idx - 1);
  $('#yrNext').onclick = () => yrShow(YR.idx + 1);
  $('#yrYear').onchange = e => go(`#/year?year=${e.target.value}`);
  $$('.yr-progress i').forEach(el => (el.onclick = () => yrShow(+el.dataset.i)));
  // Swipe on touch screens.
  let x0 = null;
  const stage = $('#yrStage');
  stage.addEventListener('touchstart', e => { x0 = e.touches[0].clientX; }, { passive: true });
  stage.addEventListener('touchend', e => {
    if (x0 === null) return;
    const dx = e.changedTouches[0].clientX - x0;
    if (Math.abs(dx) > 50) yrShow(YR.idx + (dx < 0 ? 1 : -1));
    x0 = null;
  });
}

function yrShow(i) {
  if (!YR.slides.length) return;
  i = Math.max(0, Math.min(YR.slides.length - 1, i));
  YR.idx = i;
  const s = YR.slides[i];
  const yr = $('#yr');
  if (!yr) return;
  yr.className = `yr ${s.theme}`;
  $('#yrStage').innerHTML = `<section class="yr-slide" data-key="${s.key}">${s.html}</section>`;
  $$('.yr-progress i').forEach((el, k) => el.classList.toggle('done', k <= i));
  $('#yrPrev').hidden = i === 0;
  $('#yrNext').hidden = i === YR.slides.length - 1;
  setQuery({ year: YR.year, ...(i ? { p: i } : {}) });
  yrCountUp();
  yrBindSlide(s.key);
}

function yrCountUp() {
  const els = $$('#yrStage [data-count]');
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  const t0 = performance.now(), dur = 900;
  const fmt = (el, v) => (el.dataset.fmt === 'wan' ? yrWan(Math.round(v)).v : yrNum(Math.round(v)));
  cancelAnimationFrame(YR.timer);
  const step = t => {
    const k = Math.min(1, (t - t0) / dur), e = 1 - Math.pow(1 - k, 3);
    els.forEach(el => { el.textContent = fmt(el, +el.dataset.count * e); });
    if (k < 1) YR.timer = requestAnimationFrame(step);
  };
  YR.timer = requestAnimationFrame(step);
}

function yrBindSlide(key) {
  $$('#yrStage [data-yr-next]').forEach(b => (b.onclick = () => yrShow(YR.idx + 1)));
  if (key === 'letter') {
    const ai = $('#yrLetterAI');
    if (ai) ai.onclick = yrWriteLetter;
  }
  if (key === 'share') {
    yrDrawShare($('#yrCanvas'));
    $('#yrSave').onclick = yrSaveImage;
    $('#yrAgain').onclick = () => yrShow(0);
  }
}

async function yrWriteLetter() {
  const btn = $('#yrLetterAI');
  btn.disabled = true;
  btn.innerHTML = '<span class="spinner"></span>正在写…';
  try {
    const l = await api('/api/year-review/letter', { method: 'POST', json: { year: String(YR.year) } });
    YR.data.letter = l;
    const i = YR.slides.findIndex(s => s.key === 'letter');
    YR.slides[i].html = yrLetterHTML(YR.data);
    if (YR.idx === i) yrShow(i);
    toast('换好了');
  } catch (e) {
    toast('AI 寄语生成失败：' + e.message, 5000);
    btn.disabled = false;
    btn.innerHTML = `${icon('spark')}重试`;
  }
}

// ------------------------------------------------------------ share image
// Drawn on a canvas: numbers and the title only, never a person or group.
function yrDrawShare(cv) {
  if (!cv) return;
  const r = YR.data.review, m = r.messages, mt = r.meetings, at = r.mentions;
  const g = cv.getContext('2d'), W = cv.width, H = cv.height;
  const font = (w, px) => `${w} ${px}px "PingFang SC","Microsoft YaHei","Noto Sans SC",sans-serif`;
  const bg = g.createLinearGradient(0, 0, W, H);
  bg.addColorStop(0, '#1b1f4b'); bg.addColorStop(0.55, '#3a2a7a'); bg.addColorStop(1, '#0e6b8f');
  g.fillStyle = bg; g.fillRect(0, 0, W, H);
  // soft glows
  const glow = (x, y, rad, c) => { const rg = g.createRadialGradient(x, y, 0, x, y, rad); rg.addColorStop(0, c); rg.addColorStop(1, 'rgba(0,0,0,0)'); g.fillStyle = rg; g.fillRect(0, 0, W, H); };
  glow(900, 160, 420, 'rgba(255,180,80,.35)'); glow(120, 1300, 480, 'rgba(80,200,255,.30)');

  g.fillStyle = 'rgba(255,255,255,.75)'; g.font = font(500, 34); g.fillText('钉钉助手 · 年度总结', 80, 120);
  g.fillStyle = '#fff'; g.font = font(800, 200); g.fillText(String(r.year), 72, 330);
  const t0 = r.titles[0];
  g.font = font(700, 54);
  const tw = g.measureText(t0.name).width + 72;
  g.fillStyle = 'rgba(255,214,102,.95)'; yrRound(g, 80, 380, tw, 92, 46); g.fill();
  g.fillStyle = '#3a2400'; g.fillText(t0.name, 116, 444);
  g.fillStyle = 'rgba(255,255,255,.85)'; g.font = font(400, 34); g.fillText(t0.why, 80, 530);

  const cw = yrWan(m.chars);
  // The title already tells its number; its tile makes room for another.
  const skip = { needed: 'at', writer: 'chars', meetings: 'meet', hub: 'people', multi: 'groups', steady: 'days' }[t0.key];
  const tiles = [
    m.sent && ['msgs', '发出消息', yrNum(m.sent), '条'],
    m.chars && ['chars', '敲下文字', cw.v, cw.u + '字'],
    mt.count && ['meet', '参加会议', yrNum(mt.count), '场'],
    at.of_me && ['at', '被 @', yrNum(at.of_me), '次'],
    r.social.people && ['people', '一起做事', yrNum(r.social.people), '位同事'],
    m.active_days && ['days', '在线', yrNum(m.active_days), '天'],
    mt.minutes && ['hours', '会议时长', yrNum(Math.round(mt.minutes / 60)), '小时'],
    r.social.groups && ['groups', '活跃群聊', yrNum(r.social.groups), '个'],
  ].filter(t => t && t[0] !== skip).map(t => t.slice(1)).slice(0, 6);
  const cols = 2, tW = 440, tH = 180, gx = 40, gy = 24, x0 = 80, y0 = 600;
  tiles.forEach((t, i) => {
    const x = x0 + (i % cols) * (tW + gx), y = y0 + Math.floor(i / cols) * (tH + gy);
    g.fillStyle = 'rgba(255,255,255,.10)'; yrRound(g, x, y, tW, tH, 28); g.fill();
    g.fillStyle = 'rgba(255,255,255,.7)'; g.font = font(500, 30); g.fillText(t[0], x + 36, y + 58);
    g.fillStyle = '#fff'; g.font = font(800, 72); g.fillText(t[1], x + 36, y + 140);
    const nw = g.measureText(t[1]).width;
    g.fillStyle = 'rgba(255,255,255,.8)'; g.font = font(500, 32); g.fillText(t[2], x + 44 + nw, y + 140);
  });
  const yEnd = y0 + Math.ceil(tiles.length / cols) * (tH + gy) + 40;
  g.fillStyle = '#fff'; g.font = font(600, 38);
  g.fillStyle = '#ffd666'; g.fillRect(80, yEnd - 34, 6, 90);
  g.fillStyle = '#fff';
  yrWrap(g, YR.data.letter.text, 108, yEnd, W - 188, 52, 2);
  g.fillStyle = 'rgba(255,255,255,.55)'; g.font = font(400, 24);
  const cov = r.coverage.partial && r.coverage.from ? `聊天数据：本机 ${+r.coverage.from.slice(5)}–${+r.coverage.to.slice(5)} 月记录 · ` : '';
  g.fillText(`${cov}数据仅在本机统计`, 80, H - 56);
}

function yrRound(g, x, y, w, h, rad) {
  g.beginPath();
  g.moveTo(x + rad, y); g.arcTo(x + w, y, x + w, y + h, rad); g.arcTo(x + w, y + h, x, y + h, rad);
  g.arcTo(x, y + h, x, y, rad); g.arcTo(x, y, x + w, y, rad); g.closePath();
}
const YR_NO_LINE_START = '，。、；：！？）」』”’…·';
function yrWrap(g, text, x, y, maxW, lh, maxLines = 99) {
  let line = '', n = 0;
  for (const ch of text) {
    // Punctuation never starts a line: it hangs at the end of this one.
    if (g.measureText(line + ch).width > maxW && line && !YR_NO_LINE_START.includes(ch)) {
      if (++n === maxLines) { g.fillText(line.slice(0, -1) + '…', x, y); return; }
      g.fillText(line, x, y); line = ch; y += lh;
    } else line += ch;
  }
  if (line) g.fillText(line, x, y);
}

async function yrSaveImage() {
  const btn = $('#yrSave');
  btn.disabled = true;
  try {
    const png = $('#yrCanvas').toDataURL('image/png');
    const res = await api('/api/year-review/image', { method: 'POST', json: { year: String(YR.year), png } });
    location.href = res.url; // served as an attachment: downloads in browsers and the desktop window
    toast('图片已保存');
  } catch (e) {
    toast('保存失败：' + e.message, 4000);
  }
  btn.disabled = false;
}

// ------------------------------------------------------------------ popup
// In the season the review is prepared in the background; once ready it
// pops up over whatever page is open, once per year.
async function yrPopupWatch() {
  let st;
  try { st = await api('/api/year-review/status'); } catch { st = null; }
  if (st && (!st.season || st.shown)) return;
  if (!st || !st.ready || $('#yr') || $('#yrPop')) { setTimeout(yrPopupWatch, 15000); return; }
  let d;
  try { d = await api(`/api/year-review?year=${st.year}`); } catch { setTimeout(yrPopupWatch, 60000); return; }
  if ($('#yr')) return;
  const r = d.review, m = r.messages, t0 = r.titles[0];
  const facts = [
    m.sent && `<span><b>${yrNum(m.sent)}</b>条消息</span>`,
    r.meetings.count && `<span><b>${yrNum(r.meetings.count)}</b>场会议</span>`,
    r.mentions.of_me && `<span><b>${yrNum(r.mentions.of_me)}</b>次被 @</span>`,
  ].filter(Boolean).join('');
  const pop = document.createElement('div');
  pop.className = 'yr-pop';
  pop.id = 'yrPop';
  pop.innerHTML = `<div class="yr-pop-card" role="dialog" aria-label="${r.year} 年度总结">
      <button class="yr-pop-x" title="关闭">✕</button>
      <div class="yr-kicker">钉钉助手 · 年度总结</div>
      <div class="yr-pop-year">${r.year}</div>
      <div class="yr-pop-title">你的年度称号：<b>${esc(t0.name)}</b></div>
      <div class="yr-pop-facts">${facts}</div>
      <p class="yr-pop-quote">${esc(d.letter.text)}</p>
      <div class="yr-pop-btns"><button class="yr-start" id="yrPopGo">开始回顾 →</button><button class="yr-pop-later" id="yrPopLater">稍后再看</button></div>
      <div class="yr-pop-note">之后也可以在工作台点「年度总结」打开</div>
    </div>`;
  document.body.appendChild(pop);
  api('/api/year-review/shown', { method: 'POST', json: { year: String(r.year) } }).catch(() => {});
  const close = () => pop.remove();
  $('.yr-pop-x', pop).onclick = close;
  $('#yrPopLater').onclick = close;
  pop.onclick = e => { if (e.target === pop) close(); };
  $('#yrPopGo').onclick = () => { close(); go(`#/year?year=${r.year}`); };
}
window.addEventListener('load', () => setTimeout(yrPopupWatch, 2000));

document.addEventListener('keydown', e => {
  if (!$('#yr') || e.target.closest('input,textarea,select,button,a')) return;
  if (e.key === 'ArrowRight' || e.key === ' ') { e.preventDefault(); yrShow(YR.idx + 1); }
  else if (e.key === 'ArrowLeft') yrShow(YR.idx - 1);
  else if (e.key === 'Escape') go('#/report');
});
