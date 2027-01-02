// Renders the browser's icons as small 3D scenes: swift assets/icons/render.swift internal/ui/icons [names]
import AppKit
import Metal
import SceneKit

typealias V = SCNVector3
func rgb(_ h: Int) -> NSColor { NSColor(srgbRed: CGFloat(h >> 16 & 255) / 255, green: CGFloat(h >> 8 & 255) / 255, blue: CGFloat(h & 255) / 255, alpha: 1) }
func mat(_ c: Int, metal: CGFloat = 0, rough: CGFloat = 0.3, coat: CGFloat = 0) -> SCNMaterial {
    let m = SCNMaterial()
    m.lightingModel = .physicallyBased
    m.diffuse.contents = rgb(c); m.metalness.contents = metal; m.roughness.contents = rough
    m.clearCoat.contents = coat; m.clearCoatRoughness.contents = 0.05
    m.isDoubleSided = true
    return m
}
func glow(_ c: Int) -> SCNMaterial { let m = SCNMaterial(); m.lightingModel = .constant; m.diffuse.contents = rgb(c); return m }
func node(_ g: SCNGeometry, _ m: SCNMaterial, _ p: V = V(0, 0, 0), _ r: V = V(0, 0, 0)) -> SCNNode {
    g.materials = [m]
    let n = SCNNode(geometry: g); n.position = p; n.eulerAngles = r
    return n
}
func box(_ w: CGFloat, _ h: CGFloat, _ d: CGFloat, _ r: CGFloat) -> SCNGeometry { let b = SCNBox(width: w, height: h, length: d, chamferRadius: r); b.chamferSegmentCount = 12; return b }
func cyl(_ r: CGFloat, _ h: CGFloat) -> SCNGeometry { let c = SCNCylinder(radius: r, height: h); c.radialSegmentCount = 96; return c }
func cone(_ a: CGFloat, _ b: CGFloat, _ h: CGFloat) -> SCNGeometry { let c = SCNCone(topRadius: a, bottomRadius: b, height: h); c.radialSegmentCount = 96; return c }
func caps(_ r: CGFloat, _ h: CGFloat) -> SCNGeometry { let c = SCNCapsule(capRadius: r, height: h); c.radialSegmentCount = 64; c.capSegmentCount = 32; return c }
func ring(_ a: CGFloat, _ b: CGFloat) -> SCNGeometry { let t = SCNTorus(ringRadius: a, pipeRadius: b); t.ringSegmentCount = 120; t.pipeSegmentCount = 48; return t }
func solid(_ p: NSBezierPath, _ d: CGFloat, _ c: CGFloat) -> SCNGeometry { p.flatness = 0.004; let s = SCNShape(path: p, extrusionDepth: d); s.chamferRadius = c; return s }
func poly(_ pts: [(CGFloat, CGFloat)]) -> NSBezierPath {
    let p = NSBezierPath(); p.move(to: NSPoint(x: pts[0].0, y: pts[0].1))
    for q in pts.dropFirst() { p.line(to: NSPoint(x: q.0, y: q.1)) }
    p.close(); return p
}
let half = CGFloat.pi / 2
// A rounded line, and shapes joined into one outline.
func line(_ pts: [(CGFloat, CGFloat)], _ w: CGFloat) -> CGPath {
    let p = CGMutablePath(); p.addLines(between: pts.map { CGPoint(x: $0.0, y: $0.1) })
    return p.copy(strokingWithWidth: w, lineCap: .round, lineJoin: .round, miterLimit: 2).normalized()
}
func bez(_ p: CGPath) -> NSBezierPath { NSBezierPath(cgPath: p) }
func oval(_ x: CGFloat, _ y: CGFloat, _ rx: CGFloat, _ ry: CGFloat) -> CGPath { CGPath(ellipseIn: CGRect(x: x - rx, y: y - ry, width: 2 * rx, height: 2 * ry), transform: nil) }
func crest(_ k: CGFloat) -> NSBezierPath {
    let s = NSBezierPath(); func p(_ x: CGFloat, _ y: CGFloat) -> NSPoint { NSPoint(x: x * k, y: y * k) }
    s.move(to: p(0, 0.68))
    s.curve(to: p(0.56, 0.45), controlPoint1: p(0.2, 0.52), controlPoint2: p(0.4, 0.46)); s.curve(to: p(0, -0.7), controlPoint1: p(0.58, -0.15), controlPoint2: p(0.35, -0.52))
    s.curve(to: p(-0.56, 0.45), controlPoint1: p(-0.35, -0.52), controlPoint2: p(-0.58, -0.15)); s.curve(to: p(0, 0.68), controlPoint1: p(-0.4, 0.46), controlPoint2: p(-0.2, 0.52))
    s.close(); return s
}
func gloss(_ c: Int) -> SCNMaterial { mat(c, rough: 0.18, coat: 1) }
let chrome = { mat(0xd5dade, metal: 1, rough: 0.14) }

func lens(_ sign: String) -> SCNNode {
    let n = SCNNode(), c = V(-0.3, 0.3, 0)
    n.addChildNode(node(ring(0.95, 0.15), chrome(), c, V(half, 0, 0)))
    let g = mat(0x8fd3ff, metal: 0, rough: 0.03, coat: 1); g.transparency = sign.isEmpty ? 0.5 : 0.36; g.blendMode = .alpha
    let glass = SCNSphere(radius: 0.92); glass.segmentCount = 96
    let s = node(glass, g, c); s.scale = V(1, 1, 0.16); s.renderingOrder = 5; n.addChildNode(s)
    n.addChildNode(node(cyl(0.13, 0.34), chrome(), V(0.5, -0.5, 0), V(0, 0, CGFloat.pi / 4)))
    n.addChildNode(node(caps(0.215, 1.15), mat(0xb3261e, rough: 0.22, coat: 1), V(0.98, -0.98, 0), V(0, 0, CGFloat.pi / 4)))
    if !sign.isEmpty {
        let m = sign == "+" ? mat(0x12a150, rough: 0.25, coat: 1) : mat(0xe0442e, rough: 0.25, coat: 1)
        n.addChildNode(node(box(1.02, 0.28, 0.24, 0.1), m, V(c.x, c.y, 0.2)))
        if sign == "+" { n.addChildNode(node(box(0.28, 1.02, 0.24, 0.1), m, V(c.x, c.y, 0.2))) }
    }
    return n
}

func sunny(_ n: SCNNode, _ at: V, _ r: CGFloat) {
    let s = SCNSphere(radius: r); s.segmentCount = 96; n.addChildNode(node(s, gloss(0xffb61a), at))
    for i in 0..<8 { let a = CGFloat(i) * CGFloat.pi / 4; n.addChildNode(node(caps(0.11, 0.46), gloss(0xff9a1a), V(at.x + cos(a) * (r + 0.42), at.y + sin(a) * (r + 0.42), at.z), V(0, 0, a - half))) }
}
func cloudy(_ n: SCNNode, _ at: V, _ c: Int) {
    for (x, y, r) in [(-0.8, -0.18, 0.5), (-0.1, 0.22, 0.78), (0.72, -0.08, 0.6)] as [(CGFloat, CGFloat, CGFloat)] { let s = SCNSphere(radius: r); s.segmentCount = 64; n.addChildNode(node(s, mat(c, rough: 0.35, coat: 0.6), V(at.x + x, at.y + y, at.z))) }
    n.addChildNode(node(caps(0.38, 2.6), mat(c, rough: 0.35, coat: 0.6), V(at.x, at.y - 0.3, at.z), V(0, 0, half)))
}

func display(_ w: CGFloat, _ h: CGFloat, _ screen: SCNMaterial) -> SCNNode {
    let n = SCNNode()
    n.addChildNode(node(box(w, h, 0.16, 0.07), mat(0xc3c9ce, metal: 1, rough: 0.26)))
    n.addChildNode(node(box(w - 0.13, h - 0.13, 0.04, 0.02), mat(0x0a0d10, rough: 0.1, coat: 1), V(0, 0, 0.075)))
    n.addChildNode(node(SCNPlane(width: w - 0.27, height: h - 0.27), screen, V(0, 0, 0.1)))
    return n
}
func picture(_ w: CGFloat, _ h: CGFloat, _ draw: @escaping (NSRect) -> Void) -> SCNMaterial {
    let m = SCNMaterial(); m.lightingModel = .constant
    m.diffuse.contents = NSImage(size: NSSize(width: w, height: h), flipped: false) { r in draw(r); return true }
    return m
}
func stroke(_ c: Int, _ w: CGFloat, _ pts: [(CGFloat, CGFloat)]) {
    let p = NSBezierPath(); p.move(to: NSPoint(x: pts[0].0, y: pts[0].1)); for q in pts.dropFirst() { p.line(to: NSPoint(x: q.0, y: q.1)) }
    p.lineWidth = w; p.lineCapStyle = .round; p.lineJoinStyle = .round; rgb(c).setStroke(); p.stroke()
}

func make(_ name: String) -> (SCNNode, V) {
    let n = SCNNode()
    switch name {
    case "find": return (lens(""), V(-0.1, -0.25, 0))
    case "out": return (lens("-"), V(-0.1, -0.25, 0))
    case "in": return (lens("+"), V(-0.1, -0.25, 0))
    case "print":
        n.addChildNode(node(box(1.5, 1.2, 0.05, 0.01), mat(0xffffff, rough: 0.7), V(0, 0.85, -0.3), V(-0.2, 0, 0)))
        n.addChildNode(node(box(2.5, 1.05, 1.5, 0.2), mat(0x3d7fd6, rough: 0.25, coat: 1), V(0, 0, 0)))
        n.addChildNode(node(box(2.5, 0.22, 1.5, 0.1), mat(0x23406b, rough: 0.35), V(0, -0.5, 0)))
        n.addChildNode(node(box(1.75, 0.2, 0.1, 0.03), mat(0x0c1722, rough: 0.3), V(0, -0.1, 0.73)))
        n.addChildNode(node(box(1.5, 0.05, 1.1, 0.01), mat(0xffffff, rough: 0.7), V(0, -0.22, 1.15), V(0.3, 0, 0)))
        n.addChildNode(node(SCNSphere(radius: 0.08), glow(0x62f28a), V(0.95, 0.26, 0.75)))
        return (n, V(0.38, -0.42, 0))
    case "spark":
        func star(_ r: CGFloat) -> NSBezierPath {
            let p = NSBezierPath(), k = r * 0.13
            p.move(to: NSPoint(x: 0, y: r))
            for (x, y) in [(r, 0), (0, -r), (-r, 0), (0, r)] as [(CGFloat, CGFloat)] {
                let f = p.currentPoint, c = NSPoint(x: (f.x + x) / r * k, y: (f.y + y) / r * k)
                p.curve(to: NSPoint(x: x, y: y), controlPoint1: c, controlPoint2: c)
            }
            p.close(); return p
        }
        let gold = { mat(0xffb820, metal: 0.35, rough: 0.2, coat: 1) }
        n.addChildNode(node(solid(star(1.5), 0.5, 0.13), gold(), V(-0.15, -0.15, 0)))
        n.addChildNode(node(solid(star(0.62), 0.3, 0.07), mat(0xff6a3d, metal: 0.6, rough: 0.2, coat: 1), V(1.05, 1.05, 0.1)))
        return (n, V(-0.15, -0.3, 0))
    case "term":
        let d = display(2.7, 2.1, picture(540, 420) { r in
            rgb(0x07161b).setFill(); r.fill()
            stroke(0x5dff9b, 40, [(95, 300), (190, 215), (95, 130)]); stroke(0xffffff, 40, [(255, 125), (400, 125)])
        })
        n.addChildNode(d)
        return (n, V(0.12, -0.38, 0))
    case "tabs-low", "tabs-top": // where the tabs are now
        n.addChildNode(display(2.7, 2.1, picture(540, 420) { r in
            NSGradient(colors: [rgb(0xdfe9ec), rgb(0xffffff)])!.draw(in: r, angle: 90)
            let y: CGFloat = name == "tabs-low" ? 0 : 290
            rgb(0x2b4a55).setFill(); NSRect(x: 0, y: y, width: 540, height: 130).fill()
            for (i, c) in [0xff7a1a, 0x35c3ff, 0x5dd98b].enumerated() { rgb(c).setFill(); NSBezierPath(roundedRect: NSRect(x: 28 + CGFloat(i) * 166, y: y + 28, width: 150, height: 74), xRadius: 18, yRadius: 18).fill() }
        }))
        return (n, V(0.12, -0.38, 0))
    case "side-left", "side-right": // where the tools bar is now
        n.addChildNode(display(2.7, 2.1, picture(540, 420) { r in
            NSGradient(colors: [rgb(0xdfe9ec), rgb(0xffffff)])!.draw(in: r, angle: 90)
            let x: CGFloat = name == "side-left" ? 0 : 400
            rgb(0x2b4a55).setFill(); NSRect(x: x, y: 0, width: 140, height: 420).fill()
            for (i, c) in [0xff7a1a, 0x35c3ff, 0x5dd98b].enumerated() { rgb(c).setFill(); NSBezierPath(ovalIn: NSRect(x: x + 30, y: 300 - CGFloat(i) * 130, width: 80, height: 80)).fill() }
        }))
        return (n, V(0.12, -0.38, 0))
    case "view-one", "view-grid", "view-cols", "view-rows", "view-main": // ways to arrange tabs
        let a = 0x5b9bff, b = 0x3fc98a, c = 0xffa53d, e = 0xa678f0
        let w: CGFloat = 540, h: CGFloat = 420
        let all: [String: [(CGFloat, CGFloat, CGFloat, CGFloat, Int)]] = [
            "view-one": [(0, 0, 1, 1, a)],
            "view-grid": [(0, 0.5, 0.5, 0.5, a), (0.5, 0.5, 0.5, 0.5, b), (0, 0, 0.5, 0.5, c), (0.5, 0, 0.5, 0.5, e)],
            "view-cols": [(0, 0, 0.25, 1, a), (0.25, 0, 0.25, 1, b), (0.5, 0, 0.25, 1, c), (0.75, 0, 0.25, 1, e)],
            "view-rows": [(0, 0.75, 1, 0.25, a), (0, 0.5, 1, 0.25, b), (0, 0.25, 1, 0.25, c), (0, 0, 1, 0.25, e)],
            "view-main": [(0, 0.62, 1 / 3, 0.38, b), (1 / 3, 0.62, 1 / 3, 0.38, c), (2 / 3, 0.62, 1 / 3, 0.38, e), (0, 0, 1, 0.62, a)],
        ]
        n.addChildNode(display(2.7, 2.1, picture(w, h) { r in
            rgb(0x1a2b31).setFill(); r.fill()
            for (x, y, pw, ph, col) in all[name]! { rgb(col).setFill(); NSRect(x: x * w + 11, y: y * h + 11, width: pw * w - 22, height: ph * h - 22).fill() }
        }))
        return (n, V(0.12, -0.38, 0))
    case "remote":
        let d = display(2.3, 1.55, picture(460, 310) { r in
            NSGradient(colors: [rgb(0x0b57d0), rgb(0x35c3ff)])!.draw(in: r, angle: 60)
            stroke(0xffffff, 30, [(70, 155), (210, 155)]); stroke(0xffffff, 30, [(150, 215), (212, 155), (150, 95)])
        })
        d.position = V(-0.2, 0.4, -0.2); n.addChildNode(d)
        n.addChildNode(node(box(0.32, 0.6, 0.1, 0.03), chrome(), V(-0.2, -0.6, -0.3)))
        n.addChildNode(node(box(1.15, 0.09, 0.6, 0.04), chrome(), V(-0.2, -0.9, -0.2)))
        let s = display(1.25, 0.95, picture(250, 190) { r in
            NSGradient(colors: [rgb(0xff7a1a), rgb(0xffc545)])!.draw(in: r, angle: 60); stroke(0xffffff, 22, [(60, 130), (100, 95), (60, 60)]); stroke(0xffffff, 22, [(130, 60), (190, 60)])
        })
        s.position = V(0.85, -0.52, 0.55); n.addChildNode(s)
        n.addChildNode(node(box(1.45, 0.08, 0.6, 0.04), chrome(), V(0.85, -1.01, 0.75)))
        return (n, V(0.14, -0.26, 0))
    case "undo":
        let p = NSBezierPath(), w: CGFloat = 0.27, r: CGFloat = 0.72, x: CGFloat = 0.35, c = NSPoint(x: x, y: -0.15)
        p.move(to: NSPoint(x: -1.45, y: 0.57)); p.line(to: NSPoint(x: -0.55, y: 1.38)); p.line(to: NSPoint(x: -0.55, y: c.y + r + w))
        p.line(to: NSPoint(x: x, y: c.y + r + w))
        p.appendArc(withCenter: c, radius: r + w, startAngle: 90, endAngle: -90, clockwise: true)
        p.line(to: NSPoint(x: -0.75, y: c.y - r - w)); p.line(to: NSPoint(x: -0.75, y: c.y - r + w)); p.line(to: NSPoint(x: x, y: c.y - r + w))
        p.appendArc(withCenter: c, radius: r - w, startAngle: -90, endAngle: 90, clockwise: false)
        p.line(to: NSPoint(x: -0.55, y: c.y + r - w)); p.line(to: NSPoint(x: -0.55, y: -0.24)); p.close()
        n.addChildNode(node(solid(p, 0.5, 0.1), mat(0x7b4dff, rough: 0.2, coat: 1)))
        return (n, V(-0.15, -0.3, 0))
    case "list":
        n.addChildNode(node(box(2.0, 2.6, 0.12, 0.05), mat(0x7a3b1d, rough: 0.5, coat: 0.5), V(0, 0, -0.2)))
        n.addChildNode(node(box(1.85, 2.45, 0.3, 0.02), mat(0xfff8e8, rough: 0.8), V(0.03, 0, 0)))
        n.addChildNode(node(box(2.0, 2.6, 0.1, 0.05), mat(0x9a4a22, rough: 0.42, coat: 0.6), V(0, 0, 0.2)))
        n.addChildNode(node(box(0.3, 2.62, 0.56, 0.1), mat(0x5e2b14, rough: 0.45, coat: 0.5), V(-0.92, 0, 0)))
        let s = NSBezierPath(); s.move(to: NSPoint(x: 0, y: 0.68))
        s.curve(to: NSPoint(x: 0.56, y: 0.45), controlPoint1: NSPoint(x: 0.2, y: 0.52), controlPoint2: NSPoint(x: 0.4, y: 0.46))
        s.curve(to: NSPoint(x: 0, y: -0.7), controlPoint1: NSPoint(x: 0.58, y: -0.15), controlPoint2: NSPoint(x: 0.35, y: -0.52))
        s.curve(to: NSPoint(x: -0.56, y: 0.45), controlPoint1: NSPoint(x: -0.35, y: -0.52), controlPoint2: NSPoint(x: -0.58, y: -0.15))
        s.curve(to: NSPoint(x: 0, y: 0.68), controlPoint1: NSPoint(x: -0.4, y: 0.46), controlPoint2: NSPoint(x: -0.2, y: 0.52)); s.close()
        n.addChildNode(node(solid(s, 0.16, 0.05), mat(0xffc53d, metal: 0.4, rough: 0.2, coat: 1), V(0.12, 0.1, 0.3)))
        return (n, V(0.08, -0.42, 0))
    case "trash":
        let steel = { mat(0xb9c4cb, metal: 1, rough: 0.27) }
        n.addChildNode(node(cone(0.98, 0.76, 1.95), steel(), V(0, -0.35, 0)))
        for i in 0..<20 {
            let a = CGFloat(i) / 20 * 2 * .pi
            let h = SCNNode(); h.eulerAngles = V(0, a, 0)
            h.addChildNode(node(caps(0.05, 1.7), mat(0x7e8b94, metal: 1, rough: 0.3), V(0, -0.38, 0.875), V(0.112, 0, 0))); n.addChildNode(h)
        }
        n.addChildNode(node(ring(0.77, 0.07), steel(), V(0, -1.3, 0)))
        n.addChildNode(node(cyl(1.12, 0.17), mat(0xe5392f, rough: 0.22, coat: 1), V(0, 0.74, 0)))
        n.addChildNode(node(cone(0.5, 1.02, 0.18), mat(0xe5392f, rough: 0.22, coat: 1), V(0, 0.9, 0)))
        n.addChildNode(node(ring(0.25, 0.075), chrome(), V(0, 1.02, 0), V(half, 0, 0)))
        return (n, V(0.34, 0, 0))
    case "update":
        n.addChildNode(node(solid(poly([(-0.34, 1.45), (0.34, 1.45), (0.34, 0.35), (0.92, 0.35), (0, -0.68), (-0.92, 0.35), (-0.34, 0.35)]), 0.5, 0.1), mat(0x19b35a, rough: 0.2, coat: 1)))
        let t = poly([(-1.35, -0.3), (-0.98, -0.3), (-0.98, -0.95), (0.98, -0.95), (0.98, -0.3), (1.35, -0.3), (1.35, -1.32), (-1.35, -1.32)])
        n.addChildNode(node(solid(t, 0.9, 0.08), mat(0xaeb9c2, metal: 1, rough: 0.24)))
        return (n, V(0.14, -0.32, 0))
    case "back", "fwd":
        let d: CGFloat = name == "back" ? 1 : -1
        n.addChildNode(node(solid(bez(line([(0.5 * d, 1.15), (-0.62 * d, 0), (0.5 * d, -1.15)], 0.62)), 0.55, 0.16), gloss(0xff7a1a)))
        return (n, V(0.1, 0.3 * d, 0))
    case "down":
        n.addChildNode(node(solid(bez(line([(-1.15, 0.5), (0, -0.62), (1.15, 0.5)], 0.6)), 0.5, 0.16), gloss(0xff7a1a)))
        return (n, V(-0.2, -0.15, 0))
    case "up":
        n.addChildNode(node(solid(bez(line([(0, -1.25), (0, 1)], 0.56).union(line([(-0.95, 0.15), (0, 1.1), (0.95, 0.15)], 0.56))), 0.5, 0.15), gloss(0xffffff)))
        return (n, V(-0.1, -0.25, 0))
    case "x":
        n.addChildNode(node(solid(bez(line([(-1, -1), (1, 1)], 0.6).union(line([(-1, 1), (1, -1)], 0.6))), 0.5, 0.16), gloss(0xe5392f)))
        return (n, V(-0.1, -0.25, 0))
    case "plus":
        n.addChildNode(node(solid(bez(line([(-1.2, 0), (1.2, 0)], 0.68).union(line([(0, -1.2), (0, 1.2)], 0.68))), 0.6, 0.18), gloss(0x19b35a)))
        return (n, V(0.12, -0.3, 0))
    case "ok":
        n.addChildNode(node(solid(bez(line([(-1.15, -0.05), (-0.35, -0.85), (1.15, 0.85)], 0.62)), 0.55, 0.17), gloss(0x19b35a)))
        return (n, V(-0.05, -0.25, 0))
    case "stop":
        n.addChildNode(node(box(2, 2, 0.8, 0.3), gloss(0xe5392f)))
        return (n, V(0.3, -0.4, 0))
    case "re":
        let p = CGMutablePath(); p.addArc(center: .zero, radius: 1.05, startAngle: 1, endAngle: 1 + 4.75, clockwise: false)
        let t = CGMutablePath(); t.addLines(between: [CGPoint(x: 0.12, y: 0.3), CGPoint(x: 1.5, y: 0.22), CGPoint(x: 0.98, y: 1.56)]); t.closeSubpath()
        n.addChildNode(node(solid(bez(p.copy(strokingWithWidth: 0.5, lineCap: .round, lineJoin: .round, miterLimit: 2).normalized().union(t)), 0.5, 0.13), gloss(0x0fa39a)))
        return (n, V(0.05, -0.28, 0))
    case "shield", "shield-bad":
        n.addChildNode(node(solid(crest(2.1), 0.5, 0.14), mat(0xd9dee2, metal: 1, rough: 0.16)))
        n.addChildNode(node(solid(crest(1.66), 0.5, 0.1), gloss(name == "shield" ? 0x1c8f83 : 0xd92d20), V(0, 0.02, 0.1)))
        if name == "shield" { n.addChildNode(node(solid(bez(line([(-0.42, 0.05), (-0.1, -0.28), (0.45, 0.42)], 0.24)), 0.16, 0.05), gloss(0xffffff), V(0, 0, 0.42))) }
        else { n.addChildNode(node(solid(bez(line([(0, 0.55), (0, -0.05)], 0.27)), 0.16, 0.05), gloss(0xffffff), V(0, 0, 0.42))); n.addChildNode(node(SCNSphere(radius: 0.15), gloss(0xffffff), V(0, -0.5, 0.42))) }
        return (n, V(0.05, -0.35, 0))
    case "house":
        n.addChildNode(node(box(0.36, 0.8, 0.4, 0.05), gloss(0x8a3b22), V(0.78, 0.85, -0.1)))
        n.addChildNode(node(solid(poly([(-1.02, -1.25), (1.02, -1.25), (1.02, 0.15), (0, 1.05), (-1.02, 0.15)]), 0.9, 0.06), mat(0xfff3dc, rough: 0.35, coat: 0.6)))
        n.addChildNode(node(solid(bez(line([(-1.35, 0.05), (0, 1.25), (1.35, 0.05)], 0.36)), 1.15, 0.1), gloss(0xe0442e)))
        n.addChildNode(node(box(0.62, 0.95, 0.12, 0.05), gloss(0x2f6fd0), V(0, -0.78, 0.47)))
        n.addChildNode(node(SCNSphere(radius: 0.07), gloss(0xffbe1a), V(0.18, -0.8, 0.56)))
        return (n, V(0.2, -0.32, 0))
    case "globe":
        let sea = SCNSphere(radius: 1.25); sea.segmentCount = 96
        n.addChildNode(node(sea, gloss(0x2f86e0)))
        for (x, y, rx, ry) in [(-0.45, 0.5, 0.5, 0.36), (-0.2, -0.35, 0.3, 0.5), (0.62, 0.3, 0.3, 0.42), (0.6, -0.62, 0.24, 0.16)] as [(CGFloat, CGFloat, CGFloat, CGFloat)] {
            let z = (1.25 * 1.25 - x * x - y * y).squareRoot(), s = SCNSphere(radius: 1); s.segmentCount = 64
            let l = node(s, gloss(0x3fae49), V(x * 0.97, y * 0.97, z * 0.97), V(-asin(y / 1.25), asin(x / 1.25), 0)); l.scale = V(rx, ry, 0.09); n.addChildNode(l)
        }
        n.addChildNode(node(ring(1.5, 0.09), chrome(), V(0, 0, 0), V(half, 0, 0)))
        n.addChildNode(node(cyl(0.1, 0.3), chrome(), V(0, -1.6, 0))); n.addChildNode(node(cone(0.3, 0.75, 0.22), mat(0x8a3b22, rough: 0.2, coat: 1), V(0, -1.8, 0)))
        return (n, V(0.15, -0.25, 0.25))
    case "star", "star-on":
        let p = (0..<10).map { i -> (CGFloat, CGFloat) in let a = half + CGFloat(i) * .pi / 5, r: CGFloat = i % 2 == 0 ? 1.5 : 0.72; return (r * cos(a), r * sin(a)) }
        n.addChildNode(node(solid(poly(p), 0.6, 0.2), name == "star" ? mat(0xc9d2d8, metal: 0.7, rough: 0.22, coat: 1) : mat(0xffbe1a, metal: 0.3, rough: 0.18, coat: 1)))
        return (n, V(0.05, -0.35, 0))
    case "clock":
        n.addChildNode(node(cyl(1.3, 0.4), gloss(0x2f6fd0), V(0, 0, 0), V(half, 0, 0))); n.addChildNode(node(ring(1.3, 0.17), chrome(), V(0, 0, 0.12), V(half, 0, 0)))
        n.addChildNode(node(cyl(1.14, 0.05), mat(0xffffff, rough: 0.5), V(0, 0, 0.21), V(half, 0, 0)))
        n.addChildNode(node(solid(bez(line([(0, 0.78), (0, 0), (0.52, -0.3)], 0.19)), 0.08, 0.02), gloss(0x0c2a31), V(0, 0, 0.3)))
        n.addChildNode(node(SCNSphere(radius: 0.17), gloss(0xff7a1a), V(0, 0, 0.33)))
        return (n, V(0.1, -0.35, 0))
    case "ghost":
        let p = CGMutablePath(); p.move(to: CGPoint(x: -1.05, y: -1.3)); p.addLine(to: CGPoint(x: -1.05, y: 0.35))
        p.addArc(center: CGPoint(x: 0, y: 0.35), radius: 1.05, startAngle: .pi, endAngle: 0, clockwise: true); p.addLine(to: CGPoint(x: 1.05, y: -1.3))
        for (x, y) in [(0.7, -0.95), (0.35, -1.3), (0, -0.95), (-0.35, -1.3), (-0.7, -0.95)] as [(CGFloat, CGFloat)] { p.addLine(to: CGPoint(x: x, y: y)) }
        p.closeSubpath()
        n.addChildNode(node(solid(bez(p), 0.8, 0.26), gloss(0xb9a2ff)))
        for x in [-0.36, 0.36] as [CGFloat] { let e = node(SCNSphere(radius: 0.18), gloss(0x1b1236), V(x, 0.35, 0.4)); e.scale = V(1, 1.35, 0.6); n.addChildNode(e) }
        return (n, V(0.05, -0.35, 0))
    case "gram": // a paper plane on a blue disc
        n.addChildNode(node(cyl(1.5, 0.42), gloss(0x2a9fe0), V(0, 0, 0), V(half, 0, 0)))
        n.addChildNode(node(solid(poly([(-1.0, -0.02), (0.98, 0.82), (0.62, -0.88), (0.06, -0.46), (-0.3, -0.16), (0.62, 0.52), (-0.5, -0.2)]), 0.12, 0.03), gloss(0xffffff), V(-0.02, 0, 0.3)))
        n.addChildNode(node(solid(poly([(-0.5, -0.2), (0.62, 0.52), (-0.22, -0.3), (-0.3, -0.82)]), 0.1, 0.02), mat(0xbfdcec, rough: 0.35, coat: 1), V(-0.02, 0, 0.27)))
        return (n, V(0.08, -0.32, 0))
    case "sand":
        for y in [1.3, -1.3] as [CGFloat] { n.addChildNode(node(cyl(1.0, 0.3), mat(0xc4702c, metal: 0.1, rough: 0.25, coat: 1), V(0, y, 0))) }
        for x in [0.85, -0.85] as [CGFloat] { n.addChildNode(node(cyl(0.09, 2.4), mat(0xffbe2e, metal: 0.5, rough: 0.2, coat: 1), V(x, 0, 0))) }
        let glass = mat(0xdff3f6, rough: 0.05, coat: 1); glass.transparency = 0.45
        n.addChildNode(node(cone(0.78, 0.1, 1.15), glass, V(0, 0.58, 0))); n.addChildNode(node(cone(0.1, 0.78, 1.15), glass, V(0, -0.58, 0)))
        n.addChildNode(node(cone(0.42, 0.08, 0.6), gloss(0xff7a1a), V(0, 0.34, 0))); n.addChildNode(node(cone(0.05, 0.66, 0.6), gloss(0xff7a1a), V(0, -0.82, 0)))
        return (n, V(0.15, -0.3, -0.12))
    case "key":
        let g = { mat(0xffbe2e, metal: 0.55, rough: 0.2, coat: 1) }, k = SCNNode()
        k.addChildNode(node(ring(0.58, 0.2), g(), V(-0.95, 0, 0), V(half, 0, 0))); k.addChildNode(node(caps(0.17, 2), g(), V(0.6, 0, 0), V(0, 0, half)))
        k.addChildNode(node(box(0.24, 0.55, 0.22, 0.05), g(), V(1.35, -0.3, 0))); k.addChildNode(node(box(0.24, 0.42, 0.22, 0.05), g(), V(0.9, -0.25, 0)))
        k.eulerAngles = V(0, 0, 0.78); n.addChildNode(k)
        return (n, V(0.1, -0.3, 0))
    case "bell":
        let p = NSBezierPath(); p.move(to: NSPoint(x: -1.2, y: -0.85))
        p.curve(to: NSPoint(x: -0.75, y: 0.35), controlPoint1: NSPoint(x: -0.8, y: -0.55), controlPoint2: NSPoint(x: -0.78, y: -0.1))
        p.curve(to: NSPoint(x: 0.75, y: 0.35), controlPoint1: NSPoint(x: -0.7, y: 1.5), controlPoint2: NSPoint(x: 0.7, y: 1.5))
        p.curve(to: NSPoint(x: 1.2, y: -0.85), controlPoint1: NSPoint(x: 0.78, y: -0.1), controlPoint2: NSPoint(x: 0.8, y: -0.55)); p.close()
        let g = { mat(0xffb31f, metal: 0.45, rough: 0.18, coat: 1) }
        n.addChildNode(node(solid(p, 0.9, 0.18), g())); n.addChildNode(node(SCNSphere(radius: 0.3), gloss(0xc4480d), V(0, -0.98, 0))); n.addChildNode(node(SCNSphere(radius: 0.2), g(), V(0, 1.32, 0)))
        return (n, V(0.05, -0.35, 0.12))
    case "no":
        n.addChildNode(node(ring(1.12, 0.27), gloss(0xe5392f), V(0, 0, 0), V(half, 0, 0))); n.addChildNode(node(caps(0.24, 2.3), gloss(0xe5392f), V(0, 0, 0), V(0, 0, half / 2)))
        return (n, V(0.05, -0.3, 0))
    case "gear":
        let p = NSBezierPath(), teeth = 8
        for i in 0..<teeth {
            let a = CGFloat(i) / CGFloat(teeth) * 2 * .pi
            for (da, r) in [(-0.26, 1.08), (-0.17, 1.45), (0.17, 1.45), (0.26, 1.08)] as [(CGFloat, CGFloat)] {
                let q = NSPoint(x: r * cos(a + da), y: r * sin(a + da)); if p.isEmpty { p.move(to: q) } else { p.line(to: q) }
            }
        }
        p.close()
        n.addChildNode(node(solid(bez(p.cgPath.subtracting(oval(0, 0, 0.5, 0.5))), 0.6, 0.11), mat(0xb4c0c8, metal: 1, rough: 0.2)))
        n.addChildNode(node(ring(0.54, 0.12), gloss(0xff7a1a), V(0, 0, 0.26), V(half, 0, 0)))
        return (n, V(0.15, -0.38, 0.2))
    case "new":
        n.addChildNode(node(box(2, 2.3, 0.14, 0.06), mat(0xffffff, rough: 0.5, coat: 0.3), V(-0.2, -0.1, 0)))
        for (i, w) in ([1.3, 1.3, 0.8] as [CGFloat]).enumerated() { n.addChildNode(node(box(w, 0.13, 0.05, 0.02), mat(0x8fa5ad, rough: 0.5), V(-0.35 - (1.3 - w) / 2, 0.5 - CGFloat(i) * 0.42, 0.08))) }
        let k = SCNNode(); k.addChildNode(node(cyl(0.2, 1.7), gloss(0xff7a1a))); k.addChildNode(node(cone(0.2, 0.03, 0.42), mat(0xf2cf9c, rough: 0.6), V(0, -1.06, 0)))
        k.addChildNode(node(cyl(0.21, 0.16), chrome(), V(0, 0.9, 0))); k.addChildNode(node(cyl(0.2, 0.22), gloss(0xe0244f), V(0, 1.08, 0)))
        k.position = V(0.68, 0.12, 0.4); k.eulerAngles = V(0, 0, -0.7); n.addChildNode(k)
        return (n, V(0.05, -0.25, 0))
    case "chat":
        let t = CGMutablePath(); t.addLines(between: [CGPoint(x: -1.15, y: -0.3), CGPoint(x: -1.25, y: -1.45), CGPoint(x: -0.1, y: -0.85)]); t.closeSubpath()
        n.addChildNode(node(solid(bez(oval(0, 0.1, 1.5, 1.2).union(t)), 0.7, 0.24), gloss(0xff7a1a)))
        for x in [-0.62, 0, 0.62] as [CGFloat] { n.addChildNode(node(SCNSphere(radius: 0.2), gloss(0xffffff), V(x, 0.12, 0.38))) }
        return (n, V(0.05, -0.3, 0))
    case "mic":
        let g = mat(0xc9d2d8, metal: 1, rough: 0.3)
        n.addChildNode(node(caps(0.56, 1.9), g, V(0, 0.55, 0)))
        for i in 0..<6 { n.addChildNode(node(ring(0.57, 0.035), mat(0x5b6a72, metal: 1, rough: 0.35), V(0, 1.05 - CGFloat(i) * 0.17, 0))) }
        n.addChildNode(node(ring(0.58, 0.09), gloss(0xe5392f), V(0, 0.08, 0)))
        let p = CGMutablePath(); p.addArc(center: CGPoint(x: 0, y: 0.3), radius: 0.98, startAngle: .pi, endAngle: 0, clockwise: false)
        n.addChildNode(node(solid(bez(p.copy(strokingWithWidth: 0.2, lineCap: .round, lineJoin: .round, miterLimit: 2).normalized()), 0.24, 0.07), chrome()))
        n.addChildNode(node(cyl(0.11, 0.55), chrome(), V(0, -0.95, 0))); n.addChildNode(node(cyl(0.68, 0.16), gloss(0x2f3d44), V(0, -1.28, 0)))
        return (n, V(0.16, -0.3, 0))
    case "folder":
        n.addChildNode(node(solid(poly([(-1.4, -1), (1.4, -1), (1.4, 0.85), (0.05, 0.85), (-0.2, 1.15), (-1.15, 1.15), (-1.4, 0.9)]), 0.2, 0.07), gloss(0x1f6fc4), V(0, 0, -0.25)))
        n.addChildNode(node(box(2.5, 1.6, 0.06, 0.02), mat(0xffffff, rough: 0.6), V(0, -0.02, -0.05)))
        n.addChildNode(node(box(2.86, 1.72, 0.22, 0.1), gloss(0x49a6ff), V(0, -0.2, 0.22), V(0.13, 0, 0)))
        return (n, V(0.16, -0.36, 0))
    case "load":
        n.addChildNode(node(solid(poly([(-1.35, 0.1), (-0.85, 0.1), (-0.85, -0.55), (0.85, -0.55), (0.85, 0.1), (1.35, 0.1), (1.35, -1.25), (-1.35, -1.25)]), 1.1, 0.1), gloss(0x2f6fd0)))
        n.addChildNode(node(solid(bez(line([(0, 1.35), (0, 0.05)], 0.46).union(line([(-0.62, 0.55), (0, -0.05), (0.62, 0.55)], 0.46))), 0.46, 0.13), gloss(0xff7a1a), V(0, 0.05, 0.1)))
        return (n, V(0.2, -0.34, 0))
    case "window":
        func win(_ c: Int) -> SCNNode { let w = SCNNode(); w.addChildNode(node(box(2, 1.5, 0.14, 0.07), mat(0xffffff, rough: 0.35, coat: 1))); w.addChildNode(node(box(2, 0.42, 0.18, 0.08), gloss(c), V(0, 0.55, 0.01)))
            for (i, k) in [0xff5f57, 0xfebc2e, 0x28c840].enumerated() { w.addChildNode(node(SCNSphere(radius: 0.085), gloss(k), V(-0.8 + CGFloat(i) * 0.24, 0.55, 0.11))) }; return w }
        let a = win(0x6d8b99), b = win(0x1c8f83); a.position = V(-0.38, 0.4, -0.35); b.position = V(0.38, -0.35, 0.3); n.addChildNode(a); n.addChildNode(b)
        return (n, V(0.14, -0.34, 0))
    case "film":
        n.addChildNode(node(box(2.7, 1.9, 0.5, 0.16), gloss(0x1b2f38)))
        for y in [-0.76, 0.76] as [CGFloat] { for i in 0..<5 { n.addChildNode(node(box(0.3, 0.22, 0.1, 0.05), mat(0xffffff, rough: 0.4), V(-1.08 + CGFloat(i) * 0.54, y, 0.24))) } }
        n.addChildNode(node(box(2.3, 1.08, 0.1, 0.06), gloss(0x35c3ff), V(0, 0, 0.24)))
        n.addChildNode(node(solid(poly([(-0.3, 0.42), (0.48, 0), (-0.3, -0.42)]), 0.2, 0.07), gloss(0xff7a1a), V(0, 0, 0.4)))
        return (n, V(0.12, -0.36, 0))
    case "float":
        n.addChildNode(node(box(2.7, 1.9, 0.3, 0.16), gloss(0x1b2f38), V(-0.1, 0.12, -0.2)))
        n.addChildNode(node(box(2.3, 1.5, 0.1, 0.06), gloss(0xbfd0d8), V(-0.1, 0.12, -0.04)))
        n.addChildNode(node(box(1.66, 1.14, 0.26, 0.12), gloss(0x1b2f38), V(0.66, -0.56, 0.5)))
        n.addChildNode(node(box(1.38, 0.86, 0.1, 0.05), gloss(0x35c3ff), V(0.66, -0.56, 0.62)))
        n.addChildNode(node(solid(poly([(-0.2, 0.28), (0.32, 0), (-0.2, -0.28)]), 0.16, 0.05), gloss(0xff7a1a), V(0.66, -0.56, 0.74)))
        return (n, V(0.12, -0.36, 0))
    case "compare":
        for (x, c, z) in [(-0.78, 0x2f6fd0, -0.1), (0.78, 0xff7a1a, 0.1)] as [(CGFloat, Int, CGFloat)] {
            n.addChildNode(node(box(1.32, 2.3, 0.3, 0.16), gloss(c), V(x, 0, z)))
            for (i, w) in ([0.85, 0.85, 0.5] as [CGFloat]).enumerated() { n.addChildNode(node(box(w, 0.19, 0.08, 0.04), gloss(0xffffff), V(x - (0.85 - w) / 2, 0.55 - CGFloat(i) * 0.48, z + 0.17))) }
        }
        return (n, V(0.08, -0.26, 0))
    case "chats":
        for (i, c) in [0x1c8f83, 0xffbe1a, 0xff7a1a].enumerated() {
            let k = CGFloat(i), t = CGMutablePath(); t.addLines(between: [CGPoint(x: -0.85, y: -0.25), CGPoint(x: -0.95, y: -1), CGPoint(x: -0.1, y: -0.55)]); t.closeSubpath()
            n.addChildNode(node(solid(bez(oval(0, 0.1, 1.15, 0.82).union(t)), 0.34, 0.14), gloss(c), V(0.45 - k * 0.42, 0.6 - k * 0.52, -0.5 + k * 0.5)))
        }
        return (n, V(0.06, -0.3, 0))
    case "clip":
        n.addChildNode(node(solid(bez(line([(-0.62, 0.75), (-0.62, -0.95), (-0.35, -1.3), (0.05, -1.3), (0.32, -0.95), (0.32, 1.0), (0.1, 1.32), (-0.1, 1.32), (-0.3, 1.0), (-0.3, -0.6)], 0.17)), 0.17, 0.07), chrome(), V(0.1, 0, 0), V(0, 0, -0.5)))
        return (n, V(0.1, -0.3, 0))
    case "lang":
        for (i, c) in [0x2f86e0, 0xff7a1a].enumerated() {
            let k = CGFloat(i), t = SCNText(string: i == 0 ? "A" : "ع", extrusionDepth: 0.16); t.font = .systemFont(ofSize: 1.15, weight: .bold); t.flatness = 0.02
            let (a, b) = t.boundingBox, l = node(t, gloss(0xffffff), V(-0.55 + k * 1.1 - (a.x + b.x) / 2, 0.5 - k * 0.95 - (a.y + b.y) / 2, 0.22 + k * 0.5))
            n.addChildNode(node(box(1.45, 1.45, 0.3, 0.3), gloss(c), V(-0.55 + k * 1.1, 0.5 - k * 0.95, k * 0.5))); n.addChildNode(l)
        }
        return (n, V(0.06, -0.3, 0))
    case "sum":
        n.addChildNode(node(box(2.05, 2.6, 0.16, 0.08), mat(0xffffff, rough: 0.5, coat: 0.3)))
        for (i, w) in ([1.5, 1.5, 1.5] as [CGFloat]).enumerated() { n.addChildNode(node(box(w, 0.14, 0.05, 0.02), mat(0xa9bac1, rough: 0.5), V(0, 0.92 - CGFloat(i) * 0.36, 0.09))) }
        n.addChildNode(node(box(1.72, 0.62, 0.2, 0.1), gloss(0xff7a1a), V(0, -0.72, 0.12)))
        n.addChildNode(node(box(1.2, 0.13, 0.05, 0.02), mat(0xffffff, rough: 0.5), V(0, -0.72, 0.24)))
        return (n, V(0.1, -0.35, 0))
    case "memo": // two sheets of a pad, and a pin
        for (i, c) in [0x8fd0f7, 0xffd83f].enumerated() {
            let k = CGFloat(i); n.addChildNode(node(box(2.1, 2.1, 0.12, 0.05), mat(c, rough: 0.5, coat: 0.25), V(0.22 - k * 0.34, 0.16 - k * 0.3, -0.22 + k * 0.3), V(0, 0, -0.16 + k * 0.24)))
        }
        for (i, w) in ([1.3, 1.3, 0.8] as [CGFloat]).enumerated() { n.addChildNode(node(box(w, 0.13, 0.05, 0.02), mat(0x8a6a10, rough: 0.5), V(-0.1 - (1.3 - w) / 2, 0.12 - CGFloat(i) * 0.38, 0.16), V(0, 0, 0.08))) }
        n.addChildNode(node(SCNSphere(radius: 0.27), gloss(0xe0244f), V(-0.2, 0.72, 0.36)))
        return (n, V(0.12, -0.3, 0))
    case "arch":
        n.addChildNode(node(box(2.3, 1.55, 1.5, 0.12), mat(0xd9a05b, rough: 0.5, coat: 0.3), V(0, -0.4, 0)))
        n.addChildNode(node(box(2.6, 0.62, 1.75, 0.12), mat(0xb97a35, rough: 0.45, coat: 0.4), V(0, 0.62, 0)))
        n.addChildNode(node(box(1.0, 0.5, 0.08, 0.06), mat(0xffffff, rough: 0.5), V(0, -0.35, 0.78)))
        n.addChildNode(node(box(0.6, 0.1, 0.06, 0.02), mat(0x2f6fd0, rough: 0.4), V(0, -0.35, 0.84)))
        return (n, V(0.36, -0.42, 0))
    case "heart":
        let h = NSBezierPath(); h.move(to: NSPoint(x: 0, y: -1.35))
        h.curve(to: NSPoint(x: -1.45, y: 0.45), controlPoint1: NSPoint(x: -0.5, y: -0.85), controlPoint2: NSPoint(x: -1.45, y: -0.35))
        h.curve(to: NSPoint(x: 0, y: 0.72), controlPoint1: NSPoint(x: -1.45, y: 1.5), controlPoint2: NSPoint(x: -0.3, y: 1.55))
        h.curve(to: NSPoint(x: 1.45, y: 0.45), controlPoint1: NSPoint(x: 0.3, y: 1.55), controlPoint2: NSPoint(x: 1.45, y: 1.5))
        h.curve(to: NSPoint(x: 0, y: -1.35), controlPoint1: NSPoint(x: 1.45, y: -0.35), controlPoint2: NSPoint(x: 0.5, y: -0.85)); h.close()
        n.addChildNode(node(solid(h, 0.75, 0.24), gloss(0xe5263f)))
        return (n, V(0.08, -0.3, 0))
    case "tiles":
        n.addChildNode(node(box(1.25, 2.6, 0.45, 0.2), gloss(0x1c8f83), V(-0.72, 0, 0)))
        n.addChildNode(node(box(1.25, 1.0, 0.45, 0.2), gloss(0xffbe1a), V(0.72, 0.8, 0)))
        n.addChildNode(node(box(1.25, 1.42, 0.45, 0.2), gloss(0xff7a1a), V(0.72, -0.59, 0)))
        return (n, V(0.12, -0.34, 0))
    case "apps":
        for (i, c) in [0xff7a1a, 0x1c8f83, 0x2f86e0, 0xffbe1a].enumerated() { let s = SCNSphere(radius: 0.66); s.segmentCount = 64; n.addChildNode(node(s, gloss(c), V(i % 2 == 0 ? -0.74 : 0.74, i < 2 ? 0.74 : -0.74, 0))) }
        return (n, V(0.05, -0.2, 0))
    case "more":
        for (i, c) in [0x1c8f83, 0xff7a1a, 0x2f86e0].enumerated() { let s = SCNSphere(radius: 0.5); s.segmentCount = 64; n.addChildNode(node(s, gloss(c), V(CGFloat(i - 1) * 1.15, 0, 0))) }
        return (n, V(0.05, -0.1, 0))
    case "pin":
        n.addChildNode(node(cyl(0.72, 0.28), gloss(0x2f86e0), V(0, 1.05, 0)))
        n.addChildNode(node(cone(0.36, 0.5, 0.95), gloss(0x2f86e0), V(0, 0.48, 0)))
        n.addChildNode(node(cyl(0.9, 0.24), gloss(0x2f86e0), V(0, -0.1, 0)))
        n.addChildNode(node(cone(0.1, 0.02, 1.35), chrome(), V(0, -0.88, 0)))
        return (n, V(0.2, 0, -0.5))
    case "copy":
        for (i, c) in [0x2f86e0, 0xffffff].enumerated() {
            let k = CGFloat(i); n.addChildNode(node(box(1.7, 2.1, 0.2, 0.1), mat(c, rough: 0.35, coat: 0.7), V(-0.42 + k * 0.84, 0.36 - k * 0.72, -0.3 + k * 0.6)))
        }
        for i in 0..<3 { n.addChildNode(node(box(1.1, 0.13, 0.05, 0.02), mat(0x8fa5ad, rough: 0.5), V(0.42, 0.14 - CGFloat(i) * 0.42, 0.42))) }
        return (n, V(0.08, -0.34, 0))
    // the start page
    case "news":
        n.addChildNode(node(box(2.5, 2.7, 0.3, 0.12), mat(0xf7f5ee, rough: 0.5, coat: 0.3)))
        n.addChildNode(node(box(0.5, 2.1, 0.3, 0.12), mat(0xd9d5c8, rough: 0.5), V(1.4, -0.3, -0.06)))
        n.addChildNode(node(box(2.0, 0.42, 0.1, 0.05), gloss(0x0c2a31), V(0, 0.92, 0.16)))
        n.addChildNode(node(box(0.95, 0.95, 0.1, 0.05), gloss(0xff7a1a), V(-0.52, 0.02, 0.16)))
        for i in 0..<3 { n.addChildNode(node(box(0.85, 0.14, 0.06, 0.02), mat(0x8fa5ad, rough: 0.5), V(0.57, 0.38 - CGFloat(i) * 0.35, 0.16))) }
        for i in 0..<2 { n.addChildNode(node(box(2.0, 0.14, 0.06, 0.02), mat(0x8fa5ad, rough: 0.5), V(0, -0.74 - CGFloat(i) * 0.33, 0.16))) }
        return (n, V(0.1, -0.35, 0))
    case "day":
        n.addChildNode(node(box(2.5, 2.4, 0.5, 0.2), mat(0xffffff, rough: 0.4, coat: 0.6), V(0, -0.15, 0)))
        n.addChildNode(node(box(2.52, 0.75, 0.54, 0.2), gloss(0xe0442e), V(0, 0.72, 0)))
        for x in [-0.65, 0.65] as [CGFloat] { n.addChildNode(node(caps(0.12, 0.7), chrome(), V(x, 1.12, 0.1))) }
        for y in 0..<2 { for x in 0..<3 { let on = x == 1 && y == 1; n.addChildNode(node(box(0.46, 0.44, 0.1, 0.08), on ? gloss(0xff7a1a) : mat(0xb9c8cd, rough: 0.4), V(CGFloat(x - 1) * 0.68, -0.16 - CGFloat(y) * 0.62, 0.26))) } }
        return (n, V(0.12, -0.35, 0))
    case "layer":
        for (i, c) in [0x2f86e0, 0x1c8f83, 0xff7a1a].enumerated() { n.addChildNode(node(box(2.1, 0.34, 2.1, 0.14), gloss(c), V(0, CGFloat(i - 1) * 0.68, 0), V(0, CGFloat.pi / 4, 0))) }
        return (n, V(0.55, 0, 0))
    case "bars":
        for (i, h) in ([0.9, 1.6, 1.25, 2.4] as [CGFloat]).enumerated() { n.addChildNode(node(box(0.52, h, 0.52, 0.12), gloss([0x2f86e0, 0x1c8f83, 0xffbe1a, 0xff7a1a][i]), V(CGFloat(i) * 0.72 - 1.08, h / 2 - 1.2, 0))) }
        return (n, V(0.22, -0.4, 0))
    case "compass":
        n.addChildNode(node(cyl(1.3, 0.4), gloss(0x1c8f83), V(0, 0, 0), V(half, 0, 0))); n.addChildNode(node(ring(1.3, 0.17), mat(0xffbe2e, metal: 0.55, rough: 0.2, coat: 1), V(0, 0, 0.12), V(half, 0, 0)))
        n.addChildNode(node(cyl(1.14, 0.05), mat(0xffffff, rough: 0.5), V(0, 0, 0.21), V(half, 0, 0)))
        for (c, k) in [(0xe0442e, 1), (0x35525c, -1)] as [(Int, CGFloat)] { n.addChildNode(node(solid(poly([(-0.2 * k, 0.2 * k), (0.2 * k, -0.2 * k), (0.68 * k, 0.68 * k)]), 0.1, 0.02), gloss(c), V(0, 0, 0.32))) }
        n.addChildNode(node(SCNSphere(radius: 0.14), chrome(), V(0, 0, 0.36)))
        return (n, V(0.1, -0.35, 0))
    case "kinds":
        for (i, c) in [0x2f86e0, 0xffbe1a, 0x1c8f83, 0xe0442e].enumerated() { n.addChildNode(node(box(1.16, 1.16, 0.6, 0.24), gloss(c), V(i % 2 == 0 ? -0.68 : 0.68, i < 2 ? 0.68 : -0.68, 0))) }
        return (n, V(0.15, -0.35, 0))
    case "hist":
        n.addChildNode(node(cyl(1.0, 0.3), mat(0xffffff, rough: 0.45, coat: 0.5), V(0, 0, 0), V(half, 0, 0)))
        let arc = CGMutablePath(); arc.addArc(center: .zero, radius: 1.25, startAngle: 2.75, endAngle: -2.5, clockwise: true)
        n.addChildNode(node(solid(bez(arc.copy(strokingWithWidth: 0.36, lineCap: .round, lineJoin: .round, miterLimit: 2).normalized()), 0.36, 0.12), gloss(0x1c8f83)))
        n.addChildNode(node(solid(poly([(-1.75, 0.62), (-0.55, 0.62), (-1.2, -0.28)]), 0.4, 0.1), gloss(0x1c8f83)))
        n.addChildNode(node(solid(bez(line([(0, 0.62), (0, 0), (0.45, -0.25)], 0.2)), 0.1, 0.02), gloss(0xff7a1a), V(0, 0, 0.22)))
        return (n, V(0.1, -0.3, 0))
    case "moon":
        let p = oval(0, 0, 1.35, 1.35).subtracting(oval(0.62, 0.32, 1.12, 1.12))
        n.addChildNode(node(solid(bez(p), 0.6, 0.06), mat(0xffc53a, metal: 0.25, rough: 0.2, coat: 1)))
        return (n, V(0.05, -0.3, 0))
    case "sun": sunny(n, V(0, 0, 0), 0.85); return (n, V(0.05, -0.2, 0))
    case "part": sunny(n, V(-0.55, 0.6, -0.9), 0.72); cloudy(n, V(0.15, -0.35, 0), 0xffffff); return (n, V(0.05, -0.15, 0))
    case "cloud": cloudy(n, V(-0.35, 0.4, -0.8), 0xa9bac4); cloudy(n, V(0.15, -0.2, 0), 0xffffff); return (n, V(0.05, -0.15, 0))
    case "rain":
        cloudy(n, V(0, 0.4, 0), 0xc3d0d8)
        for i in 0..<3 { n.addChildNode(node(caps(0.12, 0.6), gloss(0x2f86e0), V(CGFloat(i - 1) * 0.65, -0.85, 0), V(0, 0, -0.3))) }
        return (n, V(0.05, -0.15, 0))
    case "snow":
        cloudy(n, V(0, 0.4, 0), 0xc3d0d8)
        for i in 0..<3 { n.addChildNode(node(SCNSphere(radius: 0.2), gloss(0xffffff), V(CGFloat(i - 1) * 0.65, i == 1 ? -1.05 : -0.75, 0))) }
        return (n, V(0.05, -0.15, 0))
    case "storm":
        cloudy(n, V(0, 0.45, 0), 0x8496a3)
        n.addChildNode(node(solid(poly([(0.25, 0.1), (-0.5, -0.75), (-0.02, -0.75), (-0.25, -1.5), (0.55, -0.5), (0.08, -0.5), (0.45, 0.1)]), 0.24, 0.06), gloss(0xffbe1a), V(0, 0, 0.5)))
        return (n, V(0.05, -0.15, 0))
    case "fog":
        for (i, w) in ([2.0, 2.7, 2.2] as [CGFloat]).enumerated() { n.addChildNode(node(caps(0.22, w), gloss(i == 1 ? 0xffffff : 0xb4c3cb), V(i == 1 ? 0.15 : -0.1, 0.72 - CGFloat(i) * 0.72, 0), V(0, 0, half))) }
        return (n, V(0.05, -0.15, 0))
    case "place":
        let ball = SCNSphere(radius: 0.95); ball.segmentCount = 96; n.addChildNode(node(ball, gloss(0xe0442e), V(0, 0.5, 0))); n.addChildNode(node(cone(0.86, 0.03, 1.5), gloss(0xe0442e), V(0, -0.68, 0)))
        let hole = node(SCNSphere(radius: 0.42), mat(0xffffff, rough: 0.3, coat: 1), V(0, 0.5, 0.72)); n.addChildNode(hole)
        return (n, V(0.05, 0, 0))
    case "chip":
        for i in 0..<3 { let k = CGFloat(i - 1) * 0.6; n.addChildNode(node(box(2.9, 0.2, 0.14, 0.05), mat(0xffc53a, metal: 0.8, rough: 0.2), V(0, k, 0))); n.addChildNode(node(box(0.2, 2.9, 0.14, 0.05), mat(0xffc53a, metal: 0.8, rough: 0.2), V(k, 0, 0))) }
        n.addChildNode(node(box(2.1, 2.1, 0.44, 0.16), gloss(0x22404a))); n.addChildNode(node(box(1.1, 1.1, 0.12, 0.08), gloss(0x8a63d2), V(0, 0, 0.24)))
        return (n, V(0.12, -0.35, 0))
    case "leaf":
        let p = CGMutablePath(); p.move(to: CGPoint(x: -1.1, y: -1.1)); p.addCurve(to: CGPoint(x: 1.25, y: 1.25), control1: CGPoint(x: -1.5, y: 0.7), control2: CGPoint(x: -0.1, y: 1.35)); p.addCurve(to: CGPoint(x: -1.1, y: -1.1), control1: CGPoint(x: 1.5, y: -0.3), control2: CGPoint(x: 0.5, y: -1.5)); p.closeSubpath()
        n.addChildNode(node(solid(bez(p), 0.35, 0.14), gloss(0x3fae49))); n.addChildNode(node(solid(bez(line([(-1.5, -1.5), (0.75, 0.75)], 0.15)), 0.1, 0.02), gloss(0xd9f5c9), V(0, 0, 0.24)))
        return (n, V(0.1, -0.3, 0))
    case "ball":
        let s = SCNSphere(radius: 1.35); s.segmentCount = 96; n.addChildNode(node(s, mat(0xff7a1a, rough: 0.4, coat: 0.5)))
        for r in [V(0, 0, 0), V(half, 0, 0), V(0, 0, half)] { n.addChildNode(node(ring(1.34, 0.05), gloss(0x2a1204), V(0, 0, 0), r)) }
        return (n, V(0.45, -0.5, 0.2))
    case "atom":
        for i in 0..<3 { let r = SCNNode(); r.eulerAngles = V(0, 0, CGFloat(i) * CGFloat.pi / 3); let g = node(ring(1.4, 0.1), i == 0 ? gloss(0x2f86e0) : i == 1 ? gloss(0x1c8f83) : gloss(0x8a63d2), V(0, 0, 0), V(0.38, 0, 0)); r.addChildNode(g); n.addChildNode(r) }
        n.addChildNode(node(SCNSphere(radius: 0.4), gloss(0xff7a1a)))
        return (n, V(0, 0, 0))
    case "medic":
        n.addChildNode(node(box(2.5, 2.5, 0.5, 0.25), mat(0xffffff, rough: 0.3, coat: 1)))
        for (w, h) in [(1.6, 0.56), (0.56, 1.6)] as [(CGFloat, CGFloat)] { n.addChildNode(node(box(w, h, 0.24, 0.1), gloss(0xe0442e), V(0, 0, 0.26))) }
        return (n, V(0.12, -0.35, 0))
    case "lock", "free":
        let open = name == "free", arc = CGMutablePath(); arc.move(to: CGPoint(x: -0.62, y: open ? 0.5 : -0.2)); arc.addLine(to: CGPoint(x: -0.62, y: 0.55)); arc.addArc(center: CGPoint(x: 0, y: 0.55), radius: 0.62, startAngle: .pi, endAngle: 0, clockwise: true); arc.addLine(to: CGPoint(x: 0.62, y: -0.2))
        let bow = node(solid(bez(arc.copy(strokingWithWidth: 0.3, lineCap: .round, lineJoin: .round, miterLimit: 2).normalized()), 0.3, 0.12), chrome(), V(0, open ? 0.35 : 0.2, 0)); n.addChildNode(bow)
        n.addChildNode(node(box(2.0, 1.6, 0.8, 0.22), open ? mat(0xb9c8cd, metal: 0.5, rough: 0.25, coat: 1) : mat(0xffbe2e, metal: 0.45, rough: 0.2, coat: 1), V(0, -0.65, 0)))
        n.addChildNode(node(cyl(0.2, 0.06), gloss(0x0c2a31), V(0, -0.52, 0.41), V(half, 0, 0))); n.addChildNode(node(box(0.16, 0.5, 0.06, 0.02), gloss(0x0c2a31), V(0, -0.78, 0.41)))
        return (n, V(0.1, -0.35, 0))
    default: fatalError(name)
    }
}

// A studio: soft white panels around a grey room, which the materials reflect.
let studio = NSImage(size: NSSize(width: 1024, height: 512), flipped: false) { r in
    NSGradient(colors: [rgb(0x4a5258), rgb(0x9aa5ad), rgb(0xe9eef2)])!.draw(in: r, angle: 90)
    for (x, y, w, h, c) in [(90, 250, 190, 190, 1.0), (430, 300, 240, 120, 1.0), (790, 220, 110, 220, 0.95)] as [(CGFloat, CGFloat, CGFloat, CGFloat, CGFloat)] {
        NSColor(white: c, alpha: 1).setFill(); NSBezierPath(roundedRect: NSRect(x: x, y: y, width: w, height: h), xRadius: 24, yRadius: 24).fill()
    }
    for x in [330, 715] as [CGFloat] { rgb(0x1d2327).setFill(); NSRect(x: x, y: 120, width: 46, height: 300).fill() }
    return true
}

let out = CommandLine.arguments[1], big = 512
let bar = ["find", "out", "in", "print", "spark", "term", "remote", "undo", "list", "trash", "update", "tabs-low", "tabs-top", "side-left", "side-right", "view-one", "view-grid", "view-cols", "view-rows", "view-main", "gram", "load", "film", "float", "window", "lang", "sum", "memo", "arch", "more",
    "news", "day", "layer", "bars", "compass", "kinds", "hist", "moon", "sun", "part", "cloud", "rain", "snow", "storm", "fog", "place", "chip", "leaf", "ball", "atom", "medic", "lock", "free", "sand"]
let small = ["back", "fwd", "down", "up", "x", "plus", "ok", "stop", "re", "shield", "shield-bad", "star", "star-on", "clock", "ghost", "key", "bell", "no", "gear", "new", "chat", "house", "globe", "mic", "folder", "compare", "chats", "clip", "heart", "tiles", "apps", "pin", "copy"]
let renderer = SCNRenderer(device: MTLCreateSystemDefaultDevice(), options: nil)
let only = CommandLine.arguments.dropFirst(2) // names, to draw just those
for name in bar + small where only.isEmpty || only.contains(name) {
    let size = bar.contains(name) ? 128 : 88, edge = size / 22
    let scene = SCNScene(); scene.background.contents = NSColor.clear
    scene.lightingEnvironment.contents = studio; scene.lightingEnvironment.intensity = 1.25
    let (n, turn) = make(name); n.eulerAngles = turn; scene.rootNode.addChildNode(n)
    let sun = SCNNode(); sun.light = SCNLight(); sun.light!.type = .directional; sun.light!.intensity = 750; sun.light!.castsShadow = true
    sun.light!.shadowRadius = 8; sun.light!.shadowSampleCount = 32; sun.light!.shadowColor = NSColor(white: 0, alpha: 0.45); sun.light!.orthographicScale = 4
    sun.position = V(-3, 5, 5); sun.look(at: V(0, 0, 0)); scene.rootNode.addChildNode(sun)
    let cam = SCNNode(); cam.camera = SCNCamera(); cam.camera!.fieldOfView = 24; cam.position = V(0, 0, 9); cam.camera!.wantsHDR = false
    cam.camera!.screenSpaceAmbientOcclusionIntensity = 0.9; cam.camera!.screenSpaceAmbientOcclusionRadius = 0.25
    scene.rootNode.addChildNode(cam)
    renderer.scene = scene; renderer.pointOfView = cam
    let img = renderer.snapshot(atTime: 0, with: CGSize(width: big, height: big), antialiasingMode: .multisampling4X)
    guard let cg = img.cgImage(forProposedRect: nil, context: nil, hints: nil) else { fatalError("no image") }
    // Crop to what was drawn, then fit it in the square.
    let sp = CGColorSpace(name: CGColorSpace.sRGB)!
    let a = CGContext(data: nil, width: big, height: big, bitsPerComponent: 8, bytesPerRow: big * 4, space: sp, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    a.draw(cg, in: CGRect(x: 0, y: 0, width: big, height: big))
    let d = a.data!.assumingMemoryBound(to: UInt8.self)
    var x0 = big, x1 = 0, y0 = big, y1 = 0
    for y in 0..<big { for x in 0..<big where d[(y * big + x) * 4 + 3] > 12 { x0 = min(x0, x); x1 = max(x1, x); y0 = min(y0, y); y1 = max(y1, y) } }
    let c = a.makeImage()!.cropping(to: CGRect(x: x0, y: y0, width: x1 - x0 + 1, height: y1 - y0 + 1))!
    let k = CGFloat(size - edge) / CGFloat(max(c.width, c.height)), w = CGFloat(c.width) * k, h = CGFloat(c.height) * k
    let o = CGContext(data: nil, width: size, height: size, bitsPerComponent: 8, bytesPerRow: size * 4, space: sp, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    o.interpolationQuality = .high
    o.draw(c, in: CGRect(x: (CGFloat(size) - w) / 2, y: (CGFloat(size) - h) / 2, width: w, height: h))
    try! NSBitmapImageRep(cgImage: o.makeImage()!).representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: out + "/" + name + ".png"))
}
