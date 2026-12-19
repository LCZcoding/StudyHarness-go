import { computed, ref, onBeforeUnmount, watch } from 'vue'

export function useGuideMap(paper, tree) {
  const x=ref(0), y=ref(0), zoom=ref(1)
  const transform=computed(()=>({transform:`translate(${x.value}px,${y.value}px) scale(${zoom.value})`}))
  const pointers=new Map()
  let observer

  function center(fit=false) {
    const box=paper.value, content=tree.value
    if (!box || !content) return
    if (fit && box.clientWidth && box.clientHeight) zoom.value=Math.min(1,box.clientWidth/content.offsetWidth,box.clientHeight/content.offsetHeight)
    x.value=(box.clientWidth-content.offsetWidth*zoom.value)/2
    y.value=(box.clientHeight-content.offsetHeight*zoom.value)/2
  }

  function locate(node) {
    if (!node || !tree.value) return
    const box=paper.value.getBoundingClientRect(), rect=node.getBoundingClientRect()
    x.value+=box.left+(box.width-rect.width)/2-rect.left
    y.value+=box.top+(box.height-rect.height)/2-rect.top
  }

  function scale(value,from,to=from) {
    const rect=paper.value.getBoundingClientRect()
    const origin=from || {x:rect.left+rect.width/2,y:rect.top+rect.height/2}
    const next=Math.min(4,Math.max(Math.min(.05,zoom.value),value))
    const ratio=next/zoom.value
    x.value=(to||origin).x-rect.left-(origin.x-rect.left-x.value)*ratio
    y.value=(to||origin).y-rect.top-(origin.y-rect.top-y.value)*ratio
    zoom.value=next
  }

  function wheel(e) {
    if (!tree.value) return
    e.preventDefault()
    // Browsers expose trackpad pinch as Ctrl+wheel and omit a device type.
    if (!e.ctrlKey && !e.deltaMode && (e.deltaX || Math.abs(e.deltaY)<50)) {
      x.value-=e.deltaX
      y.value-=e.deltaY
    } else {
      scale(zoom.value*Math.exp(-Math.sign(e.deltaY)*.14),{x:e.clientX,y:e.clientY})
    }
  }

  function down(e) {
    if (!tree.value || e.button!==0 || pointers.size>=2) return
    const button=e.target.closest('button')
    if (button && e.pointerType==='mouse') return
    const capture=button || paper.value
    capture.setPointerCapture(e.pointerId)
    pointers.set(e.pointerId,{x:e.clientX,y:e.clientY})
  }
  function gesture() {
    const [a,b=a]=pointers.values()
    return {x:(a.x+b.x)/2,y:(a.y+b.y)/2,distance:Math.hypot(a.x-b.x,a.y-b.y)}
  }
  function move(e) {
    if (!pointers.has(e.pointerId)) return
    const prev=gesture()
    pointers.set(e.pointerId,{x:e.clientX,y:e.clientY})
    const next=gesture()
    scale(prev.distance ? zoom.value*next.distance/prev.distance : zoom.value,prev,next)
  }
  function end(e) { pointers.delete(e.pointerId) }

  function reset() {
    pointers.clear()
    observer?.disconnect()
  }
  watch(tree, el=>{
    reset()
    if (!el) return
    center(true)
    let width=paper.value.clientWidth,height=paper.value.clientHeight
    observer=new ResizeObserver(()=>{
      const box=paper.value
      if (!box || tree.value!==el) return
      x.value+=(box.clientWidth-width)/2
      y.value+=(box.clientHeight-height)/2
      width=box.clientWidth
      height=box.clientHeight
    })
    observer.observe(paper.value)
  },{flush:'post'})
  onBeforeUnmount(reset)
  function offset(dx,dy) { x.value+=dx; y.value+=dy }
  return {zoom,transform,center,scale,locate,offset,
    events:{wheel,pointerdown:down,pointermove:move,pointerup:end,pointercancel:end,lostpointercapture:end,
      dblclick:e=>{ if (tree.value && !e.target.closest('button')) center() }}}
}
