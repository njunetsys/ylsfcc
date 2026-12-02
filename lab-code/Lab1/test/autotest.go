// Lab1 自动测试程序
//
// 用法：
//  1. 启动学生服务器：cd ../student && go run ./cmd/server &
//  2. 运行此测试：  go run autotest.go
//
// 测试内容：
//
//	Test 1 - 连接与握手    验证 Send/Receive 基础功能（任务 A）
//	Test 2 - 移动边界      验证 handleMove 边界保护（任务 B-1）
//	Test 3 - 移动连通性    验证方向映射正确
//	Test 4 - 超范围攻击    验证 handleAttack 范围判断（任务 B-2）
//	Test 5 - 近身攻击扣血  逼近后攻击，验证命中伤害（70/40/10）与致死流程
//	Test 6 - 药水治疗      验证 handleHeal（已给出实现，反向验证）
//	Test 7 - 断线判负      验证服务器检测断线并宣布另一方获胜
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"time"
)

const serverAddr = "localhost:9000"

// ─── 协议常量（与 protocol 包保持一致，避免依赖）─────────────────────────────

const (
	MapWidth    = 20
	MapHeight   = 20
	InitHP      = 100
	AttackDmg   = 30
	AttackRange = 2
	HealAmt     = 40
	MaxPotions  = 3

	TypeJoin     = "join"
	TypeMove     = "move"
	TypeAttack   = "attack"
	TypeHeal     = "heal"
	TypeInit     = "init"
	TypeState    = "state"
	TypeEvent    = "event"
	TypeYourTurn = "your_turn"
	TypeWait     = "wait"
	TypeGameOver = "gameover"

	DirUp    = "up"
	DirDown  = "down"
	DirLeft  = "left"
	DirRight = "right"
)

// ─── 最小化 Conn ─────────────────────────────────────────────────────────────

type Msg struct {
	Type    string  `json:"type"`
	Dir     string  `json:"dir,omitempty"`
	Text    string  `json:"text,omitempty"`
	YourID  int     `json:"your_id,omitempty"`
	Players []PInfo `json:"players,omitempty"`
	Turn    int     `json:"turn,omitempty"`
	Winner  string  `json:"winner,omitempty"`
}

type PInfo struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	Potions int    `json:"potions"`
	Alive   bool   `json:"alive"`
}

type Client struct {
	conn net.Conn
	enc  *json.Encoder
	dec  *json.Decoder
}

func dial(name string) (*Client, error) {
	// 重试 3 次，等待服务器就绪
	var conn net.Conn
	var err error
	for i := 0; i < 10; i++ {
		conn, err = net.DialTimeout("tcp", serverAddr, time.Second)
		if err == nil {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, enc: json.NewEncoder(conn), dec: json.NewDecoder(conn)}
	c.send(Msg{Type: TypeJoin, Text: name})
	return c, nil
}

func (c *Client) send(m Msg) error { return c.enc.Encode(m) }
func (c *Client) recv() (Msg, error) {
	var m Msg
	c.conn.SetDeadline(time.Now().Add(3 * time.Second))
	err := c.dec.Decode(&m)
	return m, err
}
func (c *Client) close() { c.conn.Close() }

// drain 丢弃直到收到指定 type 的消息，返回该消息
func (c *Client) drain(wantType string) (Msg, error) {
	for i := 0; i < 20; i++ {
		m, err := c.recv()
		if err != nil {
			return Msg{}, err
		}
		if m.Type == wantType {
			return m, nil
		}
	}
	return Msg{}, fmt.Errorf("未收到 %s", wantType)
}

// ─── 测试框架 ────────────────────────────────────────────────────────────────

var (
	passed int
	failed int
)

func check(name string, ok bool, msg string) {
	if ok {
		passed++
		fmt.Printf("  ✅ PASS  %s\n", name)
	} else {
		failed++
		fmt.Printf("  ❌ FAIL  %s — %s\n", name, msg)
	}
}

// ─── 测试用例 ────────────────────────────────────────────────────────────────

// connectBoth 建立双人连接，完成握手，返回 (c1, c2)。
// 调用者负责关闭连接。每次测试前需要重启服务器。
func connectBoth() (c1, c2 *Client, err error) {
	c1, err = dial("Alice")
	if err != nil {
		return
	}
	c2, err = dial("Bob")
	if err != nil {
		c1.close()
		return
	}
	// 消费 init 消息
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	// 消费首次 state 广播
	c1.drain(TypeState)
	c2.drain(TypeState)
	return
}

func testConnectHandshake() {
	fmt.Println("【Test 1】连接与握手（任务 A：Send/Receive）")
	c1, err := dial("Alice")
	if err != nil {
		check("连接服务器", false, err.Error())
		return
	}
	defer c1.close()
	c2, err := dial("Bob")
	if err != nil {
		check("第二个玩家连接", false, err.Error())
		return
	}
	defer c2.close()

	m1, err := c1.drain(TypeInit)
	check("Alice 收到 init", err == nil && m1.Type == TypeInit, fmt.Sprintf("err=%v type=%s", err, m1.Type))
	check("Alice ID 非零", m1.YourID != 0, fmt.Sprintf("YourID=%d", m1.YourID))

	m2, err := c2.drain(TypeInit)
	check("Bob 收到 init", err == nil && m2.Type == TypeInit, fmt.Sprintf("err=%v", err))
	check("两人 ID 不同", m1.YourID != m2.YourID, fmt.Sprintf("都是 %d", m1.YourID))
}

func testMoveBoundary() {
	fmt.Println("【Test 2】移动边界检测（任务 B-1：handleMove）")
	c1, err := dial("Alice")
	if err != nil {
		check("连接", false, err.Error())
		return
	}
	defer c1.close()
	c2, err := dial("Bob")
	if err != nil {
		check("连接2", false, err.Error())
		return
	}
	defer c2.close()
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	c1.drain(TypeState)
	c2.drain(TypeState)

	// Alice 在 (0,0)，向上移动 —— 应撞到边界，坐标不变
	c1.drain(TypeYourTurn) // 消费 your_turn
	c1.send(Msg{Type: TypeMove, Dir: DirUp})

	// 等待 state 消息，检查坐标
	state, err := c1.drain(TypeState)
	check("收到 state", err == nil, fmt.Sprintf("%v", err))
	if err == nil && len(state.Players) > 0 {
		var alice PInfo
		for _, p := range state.Players {
			if p.ID == 1 {
				alice = p
			}
		}
		check("边界保护：Y 不小于 0", alice.Y >= 0, fmt.Sprintf("Y=%d", alice.Y))
		check("边界保护：Y 仍为 0", alice.Y == 0, fmt.Sprintf("Y=%d（期望 0）", alice.Y))
	}
}

func testMoveDirection() {
	fmt.Println("【Test 3】移动方向正确性（任务 B-1：handleMove）")
	c1, err := dial("Alice")
	if err != nil {
		check("连接", false, err.Error())
		return
	}
	defer c1.close()
	c2, err := dial("Bob")
	if err != nil {
		check("连接2", false, err.Error())
		return
	}
	defer c2.close()
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	c1.drain(TypeState)
	c2.drain(TypeState)

	// Alice 从 (0,0) 向右移动，期望 X=1
	c1.drain(TypeYourTurn)
	c1.send(Msg{Type: TypeMove, Dir: DirRight})
	state, err := c1.drain(TypeState)
	check("收到 state", err == nil, fmt.Sprintf("%v", err))
	if err == nil {
		for _, p := range state.Players {
			if p.ID == 1 {
				check("向右移动：X 增加到 1", p.X == 1, fmt.Sprintf("X=%d（期望 1）", p.X))
			}
		}
	}

	// Bob 从 (19,19) 向下移动 —— 应撞到边界
	c2.drain(TypeYourTurn)
	c2.send(Msg{Type: TypeMove, Dir: DirDown})
	state2, err := c2.drain(TypeState)
	check("Bob 收到 state", err == nil, fmt.Sprintf("%v", err))
	if err == nil {
		for _, p := range state2.Players {
			if p.ID == 2 {
				check("Bob 下边界保护：Y 仍为 19", p.Y == MapHeight-1,
					fmt.Sprintf("Y=%d（期望 %d）", p.Y, MapHeight-1))
			}
		}
	}
}

func testAttackOutOfRange() {
	fmt.Println("【Test 4】超出攻击范围（任务 B-2：handleAttack）")
	c1, err := dial("Alice")
	if err != nil {
		check("连接", false, err.Error())
		return
	}
	defer c1.close()
	c2, err := dial("Bob")
	if err != nil {
		check("连接2", false, err.Error())
		return
	}
	defer c2.close()
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	c1.drain(TypeState)
	c2.drain(TypeState)

	// Alice(0,0) 和 Bob(19,19) 距离 38 格，远超攻击范围
	c1.drain(TypeYourTurn)
	c1.send(Msg{Type: TypeAttack})

	state, err := c1.drain(TypeState)
	check("收到 state", err == nil, fmt.Sprintf("%v", err))
	if err == nil {
		for _, p := range state.Players {
			if p.ID == 2 {
				check("超远攻击：Bob HP 不变（仍为 100）",
					p.HP == InitHP, fmt.Sprintf("HP=%d（期望 %d）", p.HP, InitHP))
			}
		}
	}
}

func testAttackInRange() {
	fmt.Println("【Test 5】近身攻击扣血与致死（任务 B-2：handleAttack）")
	c1, err := dial("Alice")
	if err != nil {
		check("连接", false, err.Error())
		return
	}
	defer c1.close()
	c2, err := dial("Bob")
	if err != nil {
		check("连接2", false, err.Error())
		return
	}
	defer c2.close()
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	c1.drain(TypeState)
	c2.drain(TypeState)

	// 让 Bob 每个回合都撞下边界，保持原位 (19,19)；
	// Alice 从 (0,0) 先向右 18 步、再向下 18 步走到 (18,18)，
	// 与 Bob 的曼哈顿距离恰好为 2（在攻击范围内）。
	mv := func(c *Client, dir string) {
		c.drain(TypeYourTurn)
		c.send(Msg{Type: TypeMove, Dir: dir})
		c.drain(TypeState)
	}
	for i := 0; i < 18; i++ {
		mv(c1, DirRight)
		mv(c2, DirDown) // 撞墙，坐标不变
	}
	for i := 0; i < 18; i++ {
		mv(c1, DirDown)
		mv(c2, DirDown) // 撞墙，坐标不变
	}

	// 确认双方已近身
	infoOf := func(state Msg, id int) (PInfo, bool) {
		for _, p := range state.Players {
			if p.ID == id {
				return p, true
			}
		}
		return PInfo{}, false
	}
	st, _ := c1.drain(TypeState)
	alice, _ := infoOf(st, 1)
	bob, _ := infoOf(st, 2)
	check("Alice 已移动到 (18,18)", alice.X == 18 && alice.Y == 18,
		fmt.Sprintf("Alice=(%d,%d)", alice.X, alice.Y))
	check("Bob 保持原位 (19,19)", bob.X == 19 && bob.Y == 19,
		fmt.Sprintf("Bob=(%d,%d)", bob.X, bob.Y))

	// 近距离攻击 3 次，每次命中扣 30：HP 100 -> 70 -> 40 -> 10
	for n, want := range []int{70, 40, 10} {
		c1.drain(TypeYourTurn)
		c1.send(Msg{Type: TypeAttack})
		state, err := c1.drain(TypeState)
		check("收到第 n+1 次攻击的 state", err == nil, fmt.Sprintf("%v", err))
		if err == nil {
			if b, ok := infoOf(state, 2); ok {
				check(fmt.Sprintf("第 %d 次近身攻击后 Bob HP=%d", n+1, want),
					b.HP == want, fmt.Sprintf("Bob HP=%d（期望 %d）", b.HP, want))
			} else {
				check("state 含 Bob", false, "players 中找不到 ID=2")
			}
		}
		// Bob 回合：撞墙 move，消耗回合
		c2.drain(TypeYourTurn)
		c2.send(Msg{Type: TypeMove, Dir: DirDown})
		c2.drain(TypeState)
	}

	// 第 4 次攻击致命：服务器应广播 gameover 并宣布 Alice 获胜
	c1.drain(TypeYourTurn)
	c1.send(Msg{Type: TypeAttack})
	gv, err := c1.drain(TypeGameOver)
	check("致命一击后收到 gameover", err == nil && gv.Type == TypeGameOver,
		fmt.Sprintf("err=%v type=%s", err, gv.Type))
	check("gameover 胜者为 Alice", gv.Winner == "Alice", fmt.Sprintf("Winner='%s'", gv.Winner))
}

func testHeal() {
	fmt.Println("【Test 6】药水治疗（handleHeal，已给出实现）")
	c1, err := dial("Alice")
	if err != nil {
		check("连接", false, err.Error())
		return
	}
	defer c1.close()
	c2, err := dial("Bob")
	if err != nil {
		check("连接2", false, err.Error())
		return
	}
	defer c2.close()
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	c1.drain(TypeState)
	c2.drain(TypeState)

	// 满血使用药水，HP 不能超过 MaxHP
	c1.drain(TypeYourTurn)
	c1.send(Msg{Type: TypeHeal})
	state, err := c1.drain(TypeState)
	check("收到 state", err == nil, fmt.Sprintf("%v", err))
	if err == nil {
		for _, p := range state.Players {
			if p.ID == 1 {
				check("满血使用药水 HP 不超过上限",
					p.HP <= p.MaxHP, fmt.Sprintf("HP=%d MaxHP=%d", p.HP, p.MaxHP))
				check("使用药水后瓶数减少",
					p.Potions == MaxPotions-1, fmt.Sprintf("Potions=%d（期望 %d）", p.Potions, MaxPotions-1))
			}
		}
	}
}

func testKill() {
	fmt.Println("【Test 7】断线判负（服务器检测断线并宣布另一方获胜）")
	// 直接让 Alice 断线，验证服务器发出 gameover 且胜者为 Bob
	c1, err := dial("Alice")
	if err != nil {
		check("连接", false, err.Error())
		return
	}
	c2, err := dial("Bob")
	if err != nil {
		c1.close()
		check("连接2", false, err.Error())
		return
	}
	c1.drain(TypeInit)
	c2.drain(TypeInit)
	c1.drain(TypeState)
	c2.drain(TypeState)

	// Alice 断线，Bob 应收到 gameover 消息
	c1.drain(TypeYourTurn) // Alice 回合
	c1.close()             // Alice 断线

	// Bob 应收到 gameover（服务器检测到断线后发送）
	msg, err := c2.drain(TypeGameOver)
	check("断线触发 gameover", err == nil && msg.Type == TypeGameOver,
		fmt.Sprintf("err=%v type=%s", err, msg.Type))
	check("gameover 含胜者名字", msg.Winner != "", fmt.Sprintf("Winner='%s'", msg.Winner))
	c2.close()
}

// ─── main ────────────────────────────────────────────────────────────────────

func main() {
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Println("   BattleWorld Lab1 自动测试                        ")
	fmt.Println("   被测服务器：" + serverAddr)
	fmt.Println("═══════════════════════════════════════════════════")
	fmt.Println()

	// 等待服务器就绪
	// fmt.Print("等待服务器就绪...")
	// for i := 0; i < 20; i++ {
	// 	conn, err := net.DialTimeout("tcp", serverAddr, 500*time.Millisecond)
	// 	if err == nil {
	// 		conn.Close()
	// 		fmt.Println("OK")
	// 		break
	// 	}
	// 	if i == 19 {
	// 		fmt.Println("\n❌ 无法连接服务器，请先启动服务器：")
	// 		fmt.Println("   cd student && go run ./cmd/server")
	// 		os.Exit(1)
	// 	}
	// 	time.Sleep(500 * time.Millisecond)
	// }
	// fmt.Println()

	// 注意：每个测试用例需要服务器处于"等待 2 人连接"的初始状态。
	// Lab1 服务器只能服务一局，每个测试都需要重启服务器。
	// run_test.sh 会自动重启服务器。
	// 直接运行此文件时，每次只运行一个测试。

	testName := "all"
	if len(os.Args) > 1 {
		testName = os.Args[1]
	}

	switch testName {
	case "1":
		testConnectHandshake()
	case "2":
		testMoveBoundary()
	case "3":
		testMoveDirection()
	case "4":
		testAttackOutOfRange()
	case "5":
		testAttackInRange()
	case "6":
		testHeal()
	case "7":
		testKill()
	default:
		// run_test.sh 会分别调用，这里仅默认运行 test 1
		testConnectHandshake()
	}

	fmt.Println()
	fmt.Printf("═══════════════════════════════════════════════════\n")
	fmt.Printf("  结果：%d 通过，%d 失败\n", passed, failed)
	fmt.Printf("═══════════════════════════════════════════════════\n")
	if failed > 0 {
		os.Exit(1)
	}
}
