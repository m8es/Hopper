package ios

// The Smart Cycle bike, as its games hear it. On a tablet, the bike's
// Bluetooth reports go through Fisher-Price's Java bridge, which passes
// each change to the game's hardware object as a Unity
// message: NotifyCharacteristicsChanged("[KEY:VALUE,KEY:VALUE,...]").
// The game parses those pairs (keys and values below) and needs nothing
// else, so Hopper sends the same messages from the player's controls.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Bike is the bike's state.
type Bike struct {
	// Pedal is the pedalling speed, 0 (stopped) to 30 (as hard as a child
	// pedals), negative backwards; sent as PEDAL_SPEED by pedalFraction.
	Pedal int
	// Steer is the handlebar, -4 (full left) .. 4 (full right).
	Steer int
	// Joy is the joystick: one of "UP", "DOWN", "LEFT", "RIGHT",
	// "UP_LEFT", "UP_RIGHT", "DOWN_LEFT", "DOWN_RIGHT", or "" for none.
	Joy string
	// Left and Right are the handlebar buttons, Nav the joystick's
	// middle button.
	Left, Right, Nav bool
}

var steerNames = [9]string{"STEER_LEFT", "STEER_LL_MID", "STEER_L_MID", "STEER_L_MID_CENTER", "STEER_CENTER",
	"STEER_R_MID_CENTER", "STEER_R_MID", "STEER_RR_MID", "STEER_RIGHT"}

// bikeState is what was last sent, and the distance pedalled.
type bikeState struct {
	sent      Bike
	connected bool
	distance  float64
	lastPedal float64 // clock of the last pedal report
}

// smartCycleObject is the game object the bridge's messages go to (the
// game's hardware script, instantiated from a prefab).
const smartCycleObject = "ApiHardwareObject(Clone)"

func init() {
	ub := "com/fisherprice/smartcycle/unitybridge/UnityBridge"
	// The game asks for Bluetooth when it wants the bike: the bridge then
	// reports the bike as connected, as a paired bike does in a moment.
	connect := func(c *jcall) uint64 {
		m := c.m
		// the game acts on a change of state while it searches: connecting,
		// then connected a frame later
		m.javaLater(func() {
			m.AndroidSendMessage(smartCycleObject, "NotifyConnectionChanged", "[CONNECTED_STATUS:CONNECTING]")
			m.javaLater(func() {
				m.AndroidSendMessage(smartCycleObject, "NotifyConnectionChanged", "[CONNECTED_STATUS:CONNECTED]")
				m.bike.connected = true
				m.bike.sent = Bike{Pedal: -1 << 20} // send every control again
			})
		})
		return 0
	}
	javaMethods[ub+".enableBluetooth()V"] = connect
	javaMethods[ub+".setSleepTime(I)V"] = func(c *jcall) uint64 { return 0 }
	for _, k := range []string{"sendAllLedsCommand(ZZZZ)V", "sendFlashingCommand(IZZZZ)V", "sendJoystickLedCommand(Z)V",
		"sendLeftHandlebarLedCommand(Z)V", "sendNavigationLedCommand(Z)V", "sendRightHandlebarLedCommand(Z)V"} {
		javaMethods[ub+"."+k] = func(c *jcall) uint64 { return 0 } // the bike's lights
	}
}

func tf(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// AndroidSendMessage is UnityPlayer.UnitySendMessage: a message to a
// game object's method.
func (m *Machine) AndroidSendMessage(obj, method, msg string) {
	if m.jni == nil {
		return
	}
	j := m.jni
	// Unity 5 takes the message as a String, later ones as bytes
	const up = "com/unity3d/player/UnityPlayer.nativeUnitySendMessage(Ljava/lang/String;Ljava/lang/String;"
	if _, ok := j.natives[up+"Ljava/lang/String;)V"]; ok {
		m.CallNative(up+"Ljava/lang/String;)V", 0, j.newString(obj), j.newString(method), j.newString(msg))
		return
	}
	// some Unity versions register UnitySendMessage itself as the native
	const plain = "com/unity3d/player/UnityPlayer.UnitySendMessage(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V"
	if _, ok := j.natives[plain]; ok {
		m.CallNative(plain, 0, j.newString(obj), j.newString(method), j.newString(msg))
		return
	}
	if _, ok := j.natives[up+"[B)V"]; !ok {
		var have []string
		for k := range j.natives {
			if strings.Contains(k, "SendMessage") {
				have = append(have, k)
			}
		}
		m.logOnce(fmt.Sprintf("android: no UnitySendMessage native for %s.%s (have %v)", obj, method, have))
		return
	}
	arr := j.ref(&jobj{cls: "[B", val: jarray{[]byte(msg), 1}})
	m.CallNative(up+"[B)V", 0, j.newString(obj), j.newString(method), arr)
}

// pedalFraction is the bike's PEDAL_SPEED for a pedalling speed. The
// games read it two ways: most clamp it to -1..1 (ApiEvents'
// PedalSpeedUpdate: Barbie, SpongeBob and Tech City drive by that), while
// Hot Wheels' and Blaze's cars divide the raw value by 3.5 and Blaze's
// mini-games take 1.6 times it, up to 4 (its "pedal fast" ramp needs
// about 2.5). So a real bike pedalled hard sends about 3.5. The first half
// of Hopper's range (0-15) goes to 0..1, where the clamped games feel it
// all, and the second half on to 3.5.
func pedalFraction(p int) string {
	t := min(max(float64(p)/30, -1), 1)
	a := math.Abs(t)
	r := 2 * a
	if a > 0.5 {
		r = 1 + 5*(a-0.5)
	}
	return strconv.FormatFloat(math.Copysign(r, t), 'f', 2, 64)
}

// AndroidBike passes the bike's state to a Smart Cycle game: what changed
// at once, and the pedalling speed and distance a few times a second
// while pedalling (as the bike does).
func (m *Machine) AndroidBike(b Bike) {
	s := &m.bike
	if !s.connected {
		s.connected = true
		m.AndroidSendMessage(smartCycleObject, "NotifyConnectionChanged", "[CONNECTED_STATUS:CONNECTED]")
		s.sent = Bike{Pedal: -1 << 20} // everything differs
	}
	b.Steer = min(max(b.Steer, -4), 4)
	now := m.clock()
	var kv []string
	if b.Steer != s.sent.Steer {
		kv = append(kv, "WHEEL_DIRECTION:"+steerNames[b.Steer+4])
	}
	if b.Joy != s.sent.Joy {
		j := b.Joy
		if j == "" {
			j = "NONE"
		}
		kv = append(kv, "JOYSTICK_DIRECTION:"+j)
	}
	if b.Left != s.sent.Left {
		kv = append(kv, "HANDLEBAR_LEFT:"+tf(b.Left))
	}
	if b.Right != s.sent.Right {
		kv = append(kv, "HANDLEBAR_RIGHT:"+tf(b.Right))
	}
	if b.Nav != s.sent.Nav {
		kv = append(kv, "NAVIGATION:"+tf(b.Nav))
	}
	if b.Pedal != s.sent.Pedal || b.Pedal != 0 && now-s.lastPedal >= 0.25 {
		if s.lastPedal > 0 && now > s.lastPedal {
			s.distance += float64(abs(s.sent.Pedal)) * (now - s.lastPedal)
		}
		s.lastPedal = now
		kv = append(kv, "PEDAL_SPEED:"+pedalFraction(b.Pedal), fmt.Sprintf("PEDAL_DISTANCE:%d", int(s.distance)))
	}
	s.sent = b
	if len(kv) == 0 {
		return
	}
	m.AndroidSendMessage(smartCycleObject, "NotifyCharacteristicsChanged", "["+strings.Join(kv, ",")+"]")
}
