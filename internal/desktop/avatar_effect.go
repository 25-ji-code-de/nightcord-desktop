package desktop

import "github.com/egoist/mygo/ui/shader"

// CSS grayscale(.5) is a linear RGB matrix in sRGB space. Applying it to
// premultiplied channels preserves alpha, including translucent photos and
// antialiased edges. The avatar's existing .45 group opacity is applied later.
// Compile once; MyGo runs this effect on its GPU or software renderer.
var offlineAvatarEffect = shader.MustCompile(`package main
func ColorEffect(pos vec2, color vec4) vec4 {
    gray := dot(color.rgb, vec3(0.2126, 0.7152, 0.0722))
    return vec4(mix(color.rgb, vec3(gray), 0.5), color.a)
}
`).Effect(shader.Options{})
