"""Проверки автономного прототипа в чистом контексте Playwright."""

from pathlib import Path
from playwright.sync_api import sync_playwright


def check(page):
    errors = []
    page.on("pageerror", lambda error: errors.append(str(error)))
    page.goto(Path(__file__).with_name("index.html").resolve().as_uri())
    page.set_default_timeout(5000)

    def actions(sequence):
        for action in sequence.split():
            page.locator(f'[data-action="{action}"]').first.click()

    def submit():
        page.locator('dialog form > button:not([type])').click()

    def outcome(value):
        page.select_option('main [name=outcome]', value)

    # К-01. Зависимая точка остаётся в маршруте.
    actions("page:8 point:0 removePoint:0")
    assert "Парадный Петербург" in page.inner_text("dialog .error")
    actions("close role switch:1 page:0 offer:1 reserve:1")
    assert not page.locator("dialog[open]").count()
    actions("confirmReserve:1")
    assert page.locator("main #timer").inner_text().startswith("Осталось")
    page.reload()
    assert page.locator("main .contractLayout").count() == 1
    number = page.evaluate("db.bookings.at(-1).id")
    deadline = page.evaluate("db.bookings.at(-1).until")
    actions(f"profile:{number}")
    page.fill("dialog [name=name]", "Иван Иванов")
    submit()
    assert page.evaluate("db.bookings.at(-1).until") == deadline
    actions(f"sign:{number}:2")
    outcome("mismatch")
    actions(f"pay:{number} role switch:0 page:7")
    assert "приостановлен" in page.inner_text("main")
    actions(f"book:{number} pay:{number}")
    assert page.locator(".ticket").count() == 1
    actions("return")
    page.wait_for_selector(".bankDetails")
    assert page.locator(".bankDetails").count() == 1
    page.uncheck("[value=cash]")
    actions("report")
    assert not page.locator(".bankDetails").count()

    # К-09 и К-10. Ручная проверка, повтор и досрочное прекращение.
    actions("role switch:2:0 group:1 scan:1")
    page.fill("dialog input", str(number))
    submit()
    submit()
    actions("scan:1")
    page.fill("dialog input", str(number))
    submit()
    assert "уже отмечен" in page.inner_text("dialog .error")
    actions("close start:1")
    submit()
    actions("incident:1")
    page.fill("textarea", "Поломка")
    submit()
    actions("role switch:0 page:9 stop:1 role switch:2:0 group:1 end:1")
    page.fill("[name=text]", "Поломка автобуса")
    submit()
    assert "минут" in page.inner_text("dialog .error")
    page.fill("[name=workMinutes]", "90")
    submit()
    assert page.evaluate("amount(resource(0),tour(1))===1350 && amount(resource(4),tour(1))===900")
    assert "Отчёт гида" in page.inner_text("main")

    # К-05, К-06. После отмены ответ банка приводит к одному возврату.
    actions("role switch:1 page:0 offer:2 reserve:2 confirmReserve:2")
    number = page.evaluate("db.bookings.at(-1).id")
    actions(f"sign:{number}:1")
    outcome("wait")
    actions(f"pay:{number} role switch:0 tour:2 cancelTour:2")
    page.fill("[name=reason]", "Погода")
    submit()
    actions(f"role switch:1 page:1 book:{number} pay:{number}")
    assert not page.locator(".ticket").count()
    assert page.evaluate("returnedSum(db.bookings.at(-1))===90000")

    # К-07 и К-12. Остаток оплаты, граница суток и повтор подтверждения.
    page.evaluate("""() => {
      const b=booking(1001)
      b.entitlement=120000
      settle(requestBank(b,50000,b.bankCode),confirmed)
      refund(b,'no')
      if(operationsFor(b).at(-1).amount!==100000) throw Error('Неверный остаток')
      b.retried=true
      refund(b,'no')
      if(!b.failed || returnedSum(b)!==50000) throw Error('Повторный отказ')
      const midnight=+new Date(day(3)+'T00:00')
      const op=db.bank[0]
      op.at=midnight
      db.bank.push({...op})
      const reconcileDay=start=>reconcile(start,start+86400000,()=>true)
      if(reconcileDay(midnight-86400000).events.length || reconcileDay(midnight).events.length!==1)
        throw Error('Граница периода')
      db.bank.push({...op,amount:1})
      if(!reconcileDay(midnight).errors.length) throw Error('Расхождение суммы')
    }""")
    assert not errors, errors


if __name__ == "__main__":
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        check(browser.new_page(viewport={"width": 1440, "height": 900}))
        browser.close()
        print("Проверки пройдены")
