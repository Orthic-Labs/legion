# Assets: what each file is and how to use it

These notes were the files' header comments. Pulse keeps code free of comments, so they live here.

## `android_frame.jsx`

```text
AndroidFrame — Android设备边框（参考Pixel 8系列）

含：punch-hole相机 + 状态栏 + 导航栏 + 圆角

用法：
  <AndroidFrame time="9:41" battery={85}>
    <YourAppContent />
  </AndroidFrame>
```

## `animations.jsx`

```text
animations.jsx — 时间轴动画引擎

Stage + Sprite 模式，借鉴Remotion但轻量化。

导出（挂到 window.Animations）：
- Stage: 整个动画容器，提供时间+控制
- Sprite: 时间片段，start/end内显示，提供本地进度
- useTime(): 读全局时间（秒）
- useSprite(): 读本地进度 {t: 0→1, elapsed: seconds, duration: seconds}
- Easing: {linear, easeIn, easeOut, easeInOut, spring, anticipation}
- interpolate(t, [input0, input1], [output0, output1], easing?)

用法：
  <Stage duration={10}>
    <Sprite start={0} end={3}>
      <Title />
    </Sprite>
    <Sprite start={2} end={5}>
      <Subtitle />
    </Sprite>
  </Stage>

在Sprite子组件里用 useSprite() 读当前片段进度。
```

## `browser_window.jsx`

```text
BrowserWindow — 浏览器窗口边框（Chrome风格）

含：traffic lights + tab bar + URL bar

用法：
  <BrowserWindow url="https://example.com" title="Example">
    <YourWebPage />
  </BrowserWindow>
```

## `deck_stage.js`

```text
<deck-stage> — HTML幻灯片外壳web component

提供功能：
- 固定尺寸canvas（默认1920×1080）+ auto-scale + letterbox
- 键盘导航（←/→/Space/Home/End/Esc）
- 左右点击区域导航
- slide counter (当前/总数)
- localStorage持久化当前slide
- Speaker notes postMessage (支持外层渲染)
- Hash导航 (#slide-5 跳到第5张)
- Print-to-PDF支持 (Cmd+P / Ctrl+P 一页一slide)
- 自动给每个slide添加 data-screen-label

用法：
  <deck-stage>
    <section>Slide 1</section>
    <section>Slide 2</section>
  </deck-stage>

自定义尺寸：
  <deck-stage width="1080" height="1920">...</deck-stage>

Speaker notes：在<head>加
  <script type="application/json" id="speaker-notes">
  ["slide 1 notes", "slide 2 notes"]
  </script>
```

## `design_canvas.jsx`

```text
DesignCanvas — 变体并排网格布局

用于展示2+个静态设计variations让用户对比选择。
每个variation有label，可hover放大。

用法：
  <DesignCanvas
    title="Hero区设计探索"
    subtitle="3个方向对比"
    columns={3}
  >
    <Variation label="Minimal" description="极简克制版">
      <div>...你的设计1...</div>
    </Variation>
    <Variation label="Editorial" description="杂志编辑风">
      <div>...你的设计2...</div>
    </Variation>
    <Variation label="Brutalist" description="粗粝原始">
      <div>...你的设计3...</div>
    </Variation>
  </DesignCanvas>

配合React+Babel使用。放在合适的script里，然后window.DesignCanvas/window.Variation可用。
```

## `ios_frame.jsx`

```text
IosFrame — iPhone设备边框

参考iPhone 15 Pro（393×852 logical pixels）
含：灵动岛 + 状态栏（时间/信号/电池）+ Home Indicator + 圆角

用法：
  <IosFrame time="9:41" battery={85}>
    <YourAppContent />
  </IosFrame>

自定义：
  <IosFrame width={390} height={844} darkMode showKeyboard>
    ...
  </IosFrame>
```

## `macos_window.jsx`

```text
MacosWindow — macOS应用窗口边框（含traffic lights）

用法：
  <MacosWindow title="Finder">
    <YourAppContent />
  </MacosWindow>
```
