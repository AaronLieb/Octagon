// Reads text in images with Apple Vision, as a first guess at labels.
//
//     swiftc -O vision_ocr.swift -o .vision_ocr && ./.vision_ocr DIR > out.tsv
//
// Prints one line per PNG in DIR: id, best text, confidence.
import Foundation
import Vision
import AppKit

let dir = URL(fileURLWithPath: CommandLine.arguments[1])
let files = try FileManager.default.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil)
    .filter { $0.pathExtension == "png" }
    .sorted { $0.lastPathComponent < $1.lastPathComponent }

let queue = DispatchQueue(label: "out")
DispatchQueue.concurrentPerform(iterations: files.count) { i in
    let url = files[i]
    guard let img = NSImage(contentsOf: url),
          let cg = img.cgImage(forProposedRect: nil, context: nil, hints: nil) else { return }
    let req = VNRecognizeTextRequest()
    req.recognitionLevel = .accurate
    req.usesLanguageCorrection = false
    req.customWords = []
    try? VNImageRequestHandler(cgImage: cg).perform([req])
    var best = "", conf: Float = 0
    for obs in req.results ?? [] {
        if let c = obs.topCandidates(1).first, c.confidence >= conf {
            best = c.string; conf = c.confidence
        }
    }
    let id = url.deletingPathExtension().lastPathComponent
    queue.sync { print("\(id)\t\(best.replacingOccurrences(of: "\t", with: " "))\t\(conf)") }
}
